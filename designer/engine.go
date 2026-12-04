// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"encoding/json"
	"fmt"
	"sync"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// HostCaller is the transport the engine talks to the host through — exactly the
// api/client Caller contract, supplied by the cgo shell at Activate (or a fake in tests).
// Keeping it an interface here keeps this package cgo-free and testable.
type HostCaller interface {
	Call(method string, req []byte) ([]byte, error)
}

// Engine designs motor geometry against a live host: it computes a rough cross-section
// from a Spec and drives the host API to realize it as parameters + sketches + features.
// The current Spec is the panel's editable state; the Generate button (re)runs it.
type Engine struct {
	host HostCaller
	api  *client.Client

	mu         sync.Mutex
	spec       Spec
	generating bool // a Generate run is in flight (set under mu; see runGenerate)
}

// NewEngine binds the engine to the host transport, seeded with the default design.
//
//	eng := designer.NewEngine(caller)
func NewEngine(host HostCaller) *Engine {
	return &Engine{host: host, api: client.New(host), spec: DefaultSpec()}
}

// API exposes the underlying typed client (used by the dockable-window + geometry code).
//
//	c := eng.API()
func (e *Engine) API() *client.Client { return e.api }

// RegisterCommands registers the add-in's single Tier 3 Inspector launcher button on the
// Tools > Electromechanical ribbon panel across ZeroDoc, Part, and Assembly ribbons, plus
// the headless synthesis commands and panel-footer Reset action.
//
//	err := eng.RegisterCommands()
func (e *Engine) RegisterCommands() error {
	if err := e.createShowCommand(); err != nil {
		return err
	}
	return e.createGenerateCommands()
}

// createShowCommand registers the single ribbon launcher that opens the inspector on demand.
func (e *Engine) createShowCommand() error {
	_, err := e.api.Commands().Create(wire.CreateCommandArgs{
		ID:              ShowCommandID,
		DisplayName:     "Motor Designer",
		Ribbon:          types.PartRibbon,
		Ribbons:         []types.RibbonKey{types.ZeroDocRibbon, types.PartRibbon, types.AssemblyRibbon},
		Tab:             "Tools",
		Category:        "Electromechanical",
		Placement:       types.PlacementRibbon,
		Tooltip:         "Open the Motor Designer inspector to size and synthesize a parametric motor.",
		TooltipTitle:    "Motor Designer",
		TooltipExpanded: "Size a radial-flux PMSM cross-section and synthesize its 3D stator, rotor, and magnet assembly.",
		IconSVG:         cmdMotorDesignerSVG,
		IconSmallSVG:    ctlInrunnerSVG,
		ButtonStyle:     types.LargeIconButton,
	})
	return err
}

// headlessCommand pairs a synthesis command ID with its human-readable description.
type headlessCommand struct {
	id   string
	name string
}

// headlessGenerateCommands lists the five internal synthesis commands kept off the ribbon.
func headlessGenerateCommands() []headlessCommand {
	return []headlessCommand{
		{GenerateCommandID, "Generate Motor"},
		{GenerateOutrunnerCommandID, "Generate Outrunner Motor"},
		{GenerateParallelToothCommandID, "Generate Parallel-Tooth Slots"},
		{GenerateOpenRectCommandID, "Generate Open-Rectangular Slots"},
		{GenerateRoundBottomCommandID, "Generate Round-Bottom Slots"},
	}
}

// createGenerateCommands registers the five headless generation commands (PlacementHeadless so
// they never spill onto the ribbon) plus the panel footer's Reset action command.
func (e *Engine) createGenerateCommands() error {
	for _, c := range headlessGenerateCommands() {
		if _, err := e.api.Commands().Create(wire.CreateCommandArgs{
			ID:           c.id,
			DisplayName:  c.name,
			Tooltip:      c.name,
			IconSVG:      ctlGenerateMotorSVG,
			IconSmallSVG: ctlGenerateMotorSVG,
			Placement:    types.PlacementHeadless,
		}); err != nil {
			return err
		}
	}
	return e.createResetCommand()
}

// createResetCommand registers the panel footer's Secondary Reset action off the ribbon.
func (e *Engine) createResetCommand() error {
	_, err := e.api.Commands().Create(wire.CreateCommandArgs{
		ID:          ResetCommandID,
		DisplayName: "Reset Motor Parameters",
		Tooltip:     "Restore all Motor Designer inspector inputs to their default values.",
		Placement:   types.PlacementPanelAction,
	})
	return err
}

// Setup performs the one-time host-facing initialization: register the ribbon launcher +
// headless commands and register the Right Dock inspector in StartupOnDemand hidden mode
// (so cold startup never pops the panel open eagerly). It MUST NOT run on the host's
// session goroutine (e.g. directly inside the C-ABI Activate) because host calls block
// until the frame loop drains the dispatcher.
//
//	go func() { _ = eng.Setup() }()
func (e *Engine) Setup() error {
	if err := e.RegisterCommands(); err != nil {
		return err
	}
	_, err := e.registerPanel(e.Spec())
	return err
}

// Spec returns a copy of the engine's current design spec.
//
//	current := eng.Spec()
func (e *Engine) Spec() Spec {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.spec
}

// SetSpec replaces the engine's current design spec.
//
//	eng.SetSpec(designer.DefaultSpec())
func (e *Engine) SetSpec(s Spec) {
	e.mu.Lock()
	e.spec = s
	e.mu.Unlock()
}

// Notify receives host event bytes and dispatches command triggers, live inspector edits,
// and saved-assembly activations.
//
// CRITICAL: Notify is invoked ON the host's session goroutine (events are emitted from
// inside the frame loop). Any outbound host RPC from this goroutine deadlocks the frame
// loop, so all host calls (ShowPanel, PatchControls, LoadSpec, Generate) run on separate
// goroutines while in-memory Spec edits commit synchronously under e.mu.
//
//	eng.Notify(rawEventJSON)
func (e *Engine) Notify(ev []byte) {
	var hdr struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(ev, &hdr) != nil {
		return
	}
	switch hdr.Type {
	case wire.EventCommandStarted:
		e.handleCommand(ev)
	case wire.EventPanelValueChanged:
		e.handlePanelEdit(ev)
	case wire.EventDocumentActivated:
		go e.handleDocumentActivated(ev)
	}
}

// handleDocumentActivated repopulates the design form when the activated document is a motor
// assembly the add-in stamped: it reads the Spec back from the assembly's attribute set and
// re-shows the panel seeded with those values. Activations during our own generation are
// ignored (the assembly carries no Spec yet, and the guard avoids reentrancy).
func (e *Engine) handleDocumentActivated(ev []byte) {
	var a struct {
		ID uint64 `json:"id"`
	}
	if json.Unmarshal(ev, &a) != nil || e.isGenerating() {
		return
	}
	spec, ok, err := e.LoadSpec(a.ID)
	if err != nil || !ok {
		return
	}
	e.SetSpec(spec)
	_, _ = e.ShowPanel(spec)
}

// isGenerating reports whether a synthesis run is currently in flight.
func (e *Engine) isGenerating() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.generating
}

// handleCommand routes the add-in's commands: the "Motor Designer" launcher opens the
// inspector on demand; Reset restores DefaultSpec; the headless Generate commands run
// synthesis off the session goroutine.
func (e *Engine) handleCommand(ev []byte) {
	var c struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(ev, &c) != nil {
		return
	}
	if st, ok := slotTypeCommands()[c.Command]; ok {
		e.generateWithSlotType(st)
		return
	}
	e.dispatchCoreCommand(c.Command)
}

// dispatchCoreCommand handles the non-slot-profile commands registered by the add-in.
func (e *Engine) dispatchCoreCommand(commandID string) {
	switch commandID {
	case ShowCommandID:
		go func() { _, _ = e.ShowPanel(e.Spec()) }()
	case ResetCommandID:
		e.resetSpec()
	case GenerateCommandID:
		e.runGenerate()
	case GenerateOutrunnerCommandID:
		e.generateOutrunner()
	}
}

// resetSpec restores DefaultSpec and refreshes the inspector window off the session goroutine.
func (e *Engine) resetSpec() {
	def := DefaultSpec()
	e.SetSpec(def)
	go func() { _, _ = e.ShowPanel(def) }()
}

// generateWithSlotType sets the stator slot profile on the current spec, then generates — the
// headless counterpart of choosing a profile in the panel's slot-type dropdown.
func (e *Engine) generateWithSlotType(st SlotType) {
	e.mu.Lock()
	e.spec.SlotType = st
	e.mu.Unlock()
	e.runGenerate()
}

// generateOutrunner forces the outrunner topology onto the current spec, then generates — the
// headless counterpart of choosing "Outrunner" in the panel's topology segmented control.
func (e *Engine) generateOutrunner() {
	e.mu.Lock()
	e.spec.Type = Outrunner
	e.mu.Unlock()
	e.runGenerate()
}

// handlePanelEdit commits an inspector field edit synchronously into Spec, then asynchronously
// patches the 2D radial cross-section SVG and sizing readouts via PatchControls. Legacy
// panel-action clicks on generate/reset controls remain supported alongside footer commands.
func (e *Engine) handlePanelEdit(ev []byte) {
	var p struct {
		WindowId  string `json:"windowId"`
		ControlId string `json:"controlId"`
		Value     string `json:"value"`
	}
	if json.Unmarshal(ev, &p) != nil || p.WindowId != PanelID {
		return
	}
	if e.handleLegacyPanelAction(p.ControlId) {
		return
	}
	e.mu.Lock()
	applyControl(&e.spec, p.ControlId, p.Value)
	spec := e.spec
	e.mu.Unlock()
	go e.patchLiveSizing(spec)
}

// handleLegacyPanelAction handles direct panel-action control clicks ("generate" / "reset").
func (e *Engine) handleLegacyPanelAction(controlID string) bool {
	switch controlID {
	case generateControlID:
		e.runGenerate()
		return true
	case resetControlID:
		e.resetSpec()
		return true
	default:
		return false
	}
}

// patchLiveSizing pushes updated 2D cross-section SVG, readouts, and callout diagnostics
// into the existing inspector window without rebuilding editable controls.
func (e *Engine) patchLiveSizing(s Spec) {
	_, _ = e.api.DockableWindows().PatchControls(PanelID, liveSizingPatch(s))
}

// runGenerate launches a generation pass on its own goroutine (never the session goroutine —
// see Notify) for the CURRENT spec, so every edited field is honoured. The generating flag
// coalesces overlapping triggers so at most one run is in flight.
func (e *Engine) runGenerate() {
	e.mu.Lock()
	if e.generating {
		e.mu.Unlock()
		return
	}
	e.generating = true
	spec := e.spec
	e.mu.Unlock()

	go func() {
		e.reportOutcome(e.Generate(spec))
		e.mu.Lock()
		e.generating = false
		e.mu.Unlock()
	}()
}

// reportOutcome surfaces a Generate run's result on the host status bar — a one-line
// summary on success, the error message on failure — so a bad design is visible rather
// than silently producing nothing. Status updates are best-effort.
func (e *Engine) reportOutcome(res *GenerateResult, err error) {
	if err != nil {
		_, _ = e.api.Status().SetText("Motor Designer: generation failed — " + err.Error())
		return
	}
	msg := fmt.Sprintf("Motor Designer: generated %d magnets, stator + rotor (%s iron, %s magnets)",
		res.MagnetBodies, res.IronMaterial, res.MagnetMatID)
	_, _ = e.api.Status().SetText(msg)
}
