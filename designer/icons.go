// SPDX-License-Identifier: GPL-2.0-only

package designer

import _ "embed"

// Embedded Pure SVG 1.1 dual-theme icons for the ribbon launcher, topology controls, and
// headless synthesis commands.
var (
	//go:embed icons/cmd-motor-designer-32.svg
	cmdMotorDesignerSVG string

	//go:embed icons/ctl-inrunner-16.svg
	ctlInrunnerSVG string

	//go:embed icons/ctl-outrunner-16.svg
	ctlOutrunnerSVG string

	//go:embed icons/ctl-generate-motor-16.svg
	ctlGenerateMotorSVG string
)

// TopologyIconSVG returns the 16x16 dual-theme SVG glyph for the requested radial motor topology.
//
//	svg := designer.TopologyIconSVG(designer.Outrunner)
func TopologyIconSVG(topology MotorType) string {
	if topology == Outrunner {
		return ctlOutrunnerSVG
	}
	return ctlInrunnerSVG
}
