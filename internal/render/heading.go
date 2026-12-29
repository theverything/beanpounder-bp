package render

import (
	"fmt"
	"strings"

	"github.com/theverything/beanpounder-bp/profile"
)

// Heading is the shot-level block shown above the phases: the name, then the
// most the shot can take, give, and reach, and its temperature.
func Heading(p *profile.Profile) string {
	var b strings.Builder
	name := profile.Printable(p.Name)
	if name == "" {
		name = "(unnamed)"
	}
	fmt.Fprintf(&b, "%s%s%s — %d phases · %d bytes\n", colorBold, name, colorReset, len(p.Phases), p.SizeBytes())
	row := func(label, value string) {
		fmt.Fprintf(&b, "%s%-15s%s%s\n", colorDim, label, colorReset, value)
	}

	global := p.GlobalStopConditions
	duration := p.EstimatedDuration()
	if ms, ok := p.MaxDuration(); global.Time != nil && (!ok || ms != *global.Time) {
		duration += fmt.Sprintf(" (global stop %g s)", *global.Time/1000)
	}
	row("Duration", duration)

	dose := "no limit"
	g, ok := p.MaxDose()
	if ok {
		dose = fmt.Sprintf("up to %g g", g)
	}
	if global.Weight != nil && (!ok || g != *global.Weight) {
		dose += fmt.Sprintf(" (global stop %g g)", *global.Weight)
	}
	row("Dose out", dose)

	row("Peak pressure", peak(p, "PRESSURE"))
	row("Peak flow", peak(p, "FLOW"))
	if p.WaterTemperature != nil {
		row("Water temp", fmt.Sprintf("%g°C", *p.WaterTemperature))
	}

	// Anything else that ends the shot has no row of its own above.
	global.Time, global.Weight = nil, nil
	if hasStops(global) {
		row("Also stops at", stopsString(global))
	}
	return b.String()
}

// peak formats the highest pressure or flow the profile allows, and counts the
// phases that can go past it.
func peak(p *profile.Profile, phaseType string) string {
	top, uncapped := p.Peak(phaseType)
	if top <= 0 {
		return "no limit"
	}
	out := fmt.Sprintf("%g %s", top, profile.UnitOf(phaseType))
	switch {
	case uncapped == 1:
		out += " (1 phase has no cap)"
	case uncapped > 1:
		out += fmt.Sprintf(" (%d phases have no cap)", uncapped)
	}
	return out
}
