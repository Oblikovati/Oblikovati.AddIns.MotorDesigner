// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Option lists for the inspector's segmented and dropdown controls.
var (
	motorTypeLabels    = []string{"Inrunner", "Outrunner"}
	slotTypeOptions    = []string{string(SlotParallelTooth), string(SlotOpenRectangular), string(SlotRoundBottom)}
	magnetGradeOptions = []string{
		string(MagnetN35), string(MagnetN42), string(MagnetN42SH),
		string(MagnetN52), string(MagnetFerrite), string(MagnetSmCo),
	}
	steelGradeOptions = []string{
		string(SteelM235), string(SteelM270), string(SteelM330),
		string(SteelM400), string(SteelHiperCo),
	}
)

// specSetters maps an inspector control ID to the function that writes its edited value into Spec.
var specSetters = map[string]func(*Spec, string){
	"type":         func(s *Spec, v string) { s.Type = parseMotorType(v) },
	"torque":       func(s *Spec, v string) { s.TorqueNm = parseNum(v, s.TorqueNm) },
	"speed":        func(s *Spec, v string) { s.SpeedRPM = parseNum(v, s.SpeedRPM) },
	"poles":        func(s *Spec, v string) { s.Poles = int(parseNum(v, float64(s.Poles))) },
	"slots":        func(s *Spec, v string) { s.Slots = int(parseNum(v, float64(s.Slots))) },
	"stack_length": func(s *Spec, v string) { setStackLengthMM(s, parseNum(v, stackLengthMM(*s))) },
	"airgap_b":     func(s *Spec, v string) { s.AirgapB = parseNum(v, s.AirgapB) },
	"tooth_b":      func(s *Spec, v string) { s.ToothB = parseNum(v, s.ToothB) },
	"yoke_b":       func(s *Spec, v string) { s.YokeB = parseNum(v, s.YokeB) },
	"magnet_grade": func(s *Spec, v string) { s.MagnetGrade = MagnetGrade(v) },
	"magnet_mm":    func(s *Spec, v string) { s.MagnetMM = parseNum(v, s.MagnetMM) },
	"magnet_arc":   func(s *Spec, v string) { s.MagnetArc = parseNum(v, s.MagnetArc) },
	"airgap":       func(s *Spec, v string) { s.AirgapMM = parseNum(v, s.AirgapMM) },
	"steel_grade":  func(s *Spec, v string) { s.SteelGrade = SteelGrade(v) },
	"slot_type":    func(s *Spec, v string) { s.SlotType = SlotType(v) },
	"slot_open":    func(s *Spec, v string) { s.SlotOpeningMM = parseNum(v, s.SlotOpeningMM) },
	"tooth_tip":    func(s *Spec, v string) { s.ToothTipHeightMM = parseNum(v, s.ToothTipHeightMM) },
}

// applyControl writes one edited inspector value back into Spec, keyed by control ID.
// Unknown IDs and unparseable numbers leave the prior field value intact.
func applyControl(s *Spec, id, value string) {
	if set, ok := specSetters[id]; ok {
		set(s, value)
	}
}

// motorTypeLabel formats a MotorType as its title-cased segmented tile label.
func motorTypeLabel(t MotorType) string {
	if t == Outrunner {
		return "Outrunner"
	}
	return "Inrunner"
}

// parseMotorType accepts both title-cased UI labels ("Outrunner") and wire/enum keys ("outrunner").
func parseMotorType(value string) MotorType {
	if strings.EqualFold(strings.TrimSpace(value), string(Outrunner)) {
		return Outrunner
	}
	return Inrunner
}

// stackLengthMM derives the active lamination stack length [mm] from Spec's rotor volume and L/D.
func stackLengthMM(s Spec) float64 {
	if s.TorqueNm <= 0 || s.TRVkNm <= 0 || s.StackAspect <= 0 {
		return 0
	}
	vol := rotorVolume(s.TorqueNm, s.TRVkNm)
	boreM := boreDiameter(vol, s.StackAspect)
	return activeLength(boreM, s.StackAspect) * 1000
}

// setStackLengthMM updates StackAspect (L/D) so Compute yields the target stack length [mm]
// while preserving the rated rotor volume V = (pi/4) * D^2 * L.
func setStackLengthMM(s *Spec, lengthMM float64) {
	if lengthMM <= 0 || s.TorqueNm <= 0 || s.TRVkNm <= 0 {
		return
	}
	vol := rotorVolume(s.TorqueNm, s.TRVkNm)
	lM := lengthMM / 1000
	s.StackAspect = math.Sqrt((math.Pi * lM * lM * lM) / (4 * vol))
}

// ratedPowerKW returns the mechanical shaft power P = T * omega in kilowatts.
func ratedPowerKW(s Spec) float64 {
	return s.TorqueNm * (s.SpeedRPM * 2 * math.Pi / 60) / 1000
}

// formatCompactFloat formats a floating-point driver concisely without trailing zeros.
func formatCompactFloat(v float64) string {
	return fmt.Sprintf("%g", v)
}

// parseNum reads the leading number from a form value (e.g. "46.7 mm" -> 46.7), returning
// fallback when there is no parseable number so a half-typed field never zeroes Spec.
func parseNum(value string, fallback float64) float64 {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return fallback
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return fallback
	}
	return v
}
