// Package render produces human-readable output: summaries, phase cards, an ANSI
// curve preview, and profile diffs.
package render

import (
	"fmt"
	"math"
	"strings"

	"github.com/theverything/beanpounder-bp/internal/profile"
)

const (
	colorPressure = "\x1b[38;5;208m" // orange, like the web editor
	colorFlow     = "\x1b[38;5;39m"  // blue
	colorDim      = "\x1b[2m"
	colorReset    = "\x1b[0m"
)

// heading is the shot-level lines above the phases: name, size, and temperature.
func heading(p *profile.Profile) string {
	var b strings.Builder
	name := profile.Printable(p.Name)
	if name == "" {
		name = "(unnamed)"
	}
	fmt.Fprintf(&b, "%s — %d phases · %s · %d bytes\n", name, len(p.Phases), p.EstimatedDuration(), p.SizeBytes())
	if p.WaterTemperature != nil {
		fmt.Fprintf(&b, "water temp: %g°C\n", *p.WaterTemperature)
	}
	return b.String()
}

func globalStopsLine(p *profile.Profile) string {
	if hasStops(p.GlobalStopConditions) {
		return fmt.Sprintf("Global stops: %s\n", stopsString(p.GlobalStopConditions))
	}
	return "Global stops: none (manual finish)\n"
}

// Summary renders a compact text summary of a profile.
func Summary(p *profile.Profile) string {
	var b strings.Builder
	b.WriteString(heading(p))
	for i, ph := range p.Phases {
		fmt.Fprintf(&b, "  %2d. %-8s ", i+1, profile.Printable(ph.Type))
		if ph.Target.Start != nil {
			if *ph.Target.Start == -1 {
				fmt.Fprintf(&b, "measured→%g %s  ", ph.Target.End, unitOf(ph.Type))
			} else {
				fmt.Fprintf(&b, "%g→%g %s  ", *ph.Target.Start, ph.Target.End, unitOf(ph.Type))
			}
		} else {
			fmt.Fprintf(&b, "→%g %s  ", ph.Target.End, unitOf(ph.Type))
		}
		fmt.Fprintf(&b, "%-12s %.1fs", profile.Printable(ph.Target.Curve), ph.Target.Time/1000)
		if ph.Target.Adaptive != nil && *ph.Target.Adaptive {
			b.WriteString("  [adaptive]")
		}
		if ph.Restriction != nil && *ph.Restriction > 0 {
			if ph.Type == "PRESSURE" {
				fmt.Fprintf(&b, "  cap %g ml/s", *ph.Restriction)
			} else {
				fmt.Fprintf(&b, "  cap %g bar", *ph.Restriction)
			}
		}
		b.WriteString("  stops: ")
		b.WriteString(stopsString(ph.StopConditions))
		b.WriteString("\n")
	}
	b.WriteString(globalStopsLine(p))
	return b.String()
}

func unitOf(t string) string {
	if t == "FLOW" {
		return "ml/s"
	}
	return "bar"
}

func hasStops(s profile.StopConditions) bool {
	return s.Time != nil || s.PressureAbove != nil || s.PressureBelow != nil ||
		s.FlowAbove != nil || s.FlowBelow != nil || s.WaterPumpedInPhase != nil ||
		s.WaterPumped != nil || s.Weight != nil
}

func stopsString(s profile.StopConditions) string {
	parts := stopParts(s)
	if len(parts) == 0 {
		return "(none)"
	}
	return strings.Join(parts, " or ")
}

// stopParts describes each stop that is set.
func stopParts(s profile.StopConditions) []string {
	var parts []string
	if s.Time != nil {
		parts = append(parts, fmt.Sprintf("time %g s", *s.Time/1000))
	}
	if s.PressureAbove != nil {
		parts = append(parts, fmt.Sprintf("press ≥%g bar", *s.PressureAbove))
	}
	if s.PressureBelow != nil {
		parts = append(parts, fmt.Sprintf("press ≤%g bar", *s.PressureBelow))
	}
	if s.FlowAbove != nil {
		parts = append(parts, fmt.Sprintf("flow ≥%g ml/s", *s.FlowAbove))
	}
	if s.FlowBelow != nil {
		parts = append(parts, fmt.Sprintf("flow ≤%g ml/s", *s.FlowBelow))
	}
	if s.WaterPumpedInPhase != nil {
		parts = append(parts, fmt.Sprintf("%g g pumped (phase)", *s.WaterPumpedInPhase))
	}
	if s.WaterPumped != nil {
		parts = append(parts, fmt.Sprintf("%g g pumped (shot)", *s.WaterPumped))
	}
	if s.Weight != nil {
		parts = append(parts, fmt.Sprintf("%g g weight", *s.Weight))
	}
	return parts
}

// Curve renders an ASCII/ANSI preview of the profile over time. Pressure is
// scaled 0–12 bar (orange), flow 0–10 ml/s (blue); restriction caps are dashed.
// Phase widths come from Profile.PhaseDurations, so a phase that ends early on
// weight or pressure is drawn at its longest. It is an approximation for
// review, not a device-accurate plot.
func Curve(p *profile.Profile, width, height int) string {
	if width < 20 {
		width = 20
	}
	if height < 8 {
		height = 8
	}
	durations, _ := p.PhaseDurations()
	total := 0.0
	for _, d := range durations {
		total += d
	}
	if total <= 0 {
		total = 1
	}

	// grid[y][x]: 0 empty, 1 pressure, 2 flow, 3 boundary, 4 pressure-cap, 5 flow-cap
	grid := make([][]byte, height)
	for y := range grid {
		grid[y] = make([]byte, width)
	}

	plot := func(value, max float64) int {
		y := int((1 - value/max) * float64(height-1))
		return clamp(y, 0, height-1)
	}
	xOf := func(ms float64) int {
		return clamp(int(ms/total*float64(width-1)), 0, width-1)
	}

	ease := func(curve string, t float64) float64 {
		switch curve {
		case "EASE_IN":
			return t * t
		case "EASE_OUT":
			return 1 - (1-t)*(1-t)
		case "EASE_IN_OUT":
			if t < 0.5 {
				return 2 * t * t
			}
			return 1 - math.Pow(-2*t+2, 2)/2
		default:
			return t
		}
	}

	// prev is the value the previous phase reached, in that phase's unit.
	prev, prevType, prevCap := 0.0, "", 0.0
	acc := 0.0
	for i, ph := range p.Phases {
		dur := durations[i]
		if dur <= 0 {
			continue // the global time stop ends the shot before this phase
		}
		x0, x1 := xOf(acc), xOf(acc+dur)

		// boundary marker between phases
		if i > 0 {
			for y := 0; y < height; y += 2 {
				if grid[y][x0] == 0 {
					grid[y][x0] = 3
				}
			}
		}

		isFlow := ph.Type == "FLOW"
		vmax, layer := 12.0, byte(1)
		capMax, capLayer := 10.0, byte(5)
		if isFlow {
			vmax, layer = 10.0, 2
			capMax, capLayer = 12.0, 4
		}

		// A missing or live (-1) start continues from the previous phase. Across a
		// type change, the previous phase's cap is the best guess in this unit.
		start := prev
		if prevType != "" && prevType != ph.Type {
			start = prevCap
		}
		if ph.Target.Start != nil && *ph.Target.Start != -1 {
			start = *ph.Target.Start
		}
		valueAt := func(ms float64) float64 {
			if ph.Target.Curve == "INSTANT" || ms >= ph.Target.Time {
				return ph.Target.End
			}
			return start + (ph.Target.End-start)*ease(ph.Target.Curve, max(0, ms)/ph.Target.Time)
		}

		// Trace the target, joining rows so jumps and steep ramps stay connected.
		lastY := plot(valueAt(0), vmax)
		if prevType == ph.Type {
			lastY = plot(prev, vmax)
		}
		for x := x0; x <= x1; x++ {
			ms := min(float64(x)/float64(width-1)*total-acc, dur)
			if x == x1 {
				ms = dur
			}
			y := plot(valueAt(ms), vmax)
			for yy := min(lastY, y); yy <= max(lastY, y); yy++ {
				grid[yy][x] = layer
			}
			lastY = y
		}

		// Restriction cap, dashed across this phase only. A PRESSURE phase caps
		// flow (blue, 0-10 scale); a FLOW phase caps pressure (orange, 0-12).
		prevCap = 0
		if ph.Restriction != nil && *ph.Restriction > 0 {
			prevCap = *ph.Restriction
			y := plot(prevCap, capMax)
			for x := x0; x <= x1; x += 2 {
				if grid[y][x] == 0 || grid[y][x] == 3 {
					grid[y][x] = capLayer
				}
			}
		}
		prev, prevType = valueAt(dur), ph.Type
		acc += dur
	}

	var b strings.Builder
	for y := range grid {
		for x := range grid[y] {
			switch grid[y][x] {
			case 1:
				b.WriteString(colorPressure + "●" + colorReset)
			case 2:
				b.WriteString(colorFlow + "●" + colorReset)
			case 3:
				b.WriteString(colorDim + "┊" + colorReset)
			case 4:
				b.WriteString(colorPressure + "┄" + colorReset)
			case 5:
				b.WriteString(colorFlow + "┄" + colorReset)
			default:
				b.WriteString("·")
			}
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%s0s … %.1fs%s  legend: %s●%s pressure (0–12 bar)  %s●%s flow (0–10 ml/s)  %s┄%s cap",
		colorDim, total/1000, colorReset,
		colorPressure, colorReset, colorFlow, colorReset, colorDim, colorReset)
	return b.String()
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Diff returns human-readable differences between two profiles (normalized).
func Diff(a, b *profile.Profile) []string {
	na, nb := a.Normalize(), b.Normalize()
	var out []string
	cmp := func(field string, va, vb any) {
		if fmt.Sprint(va) != fmt.Sprint(vb) {
			out = append(out, fmt.Sprintf("%s: %v → %v", field, va, vb))
		}
	}
	if na.Name != nb.Name {
		cmp("name", na.Name, nb.Name)
	}
	if na.WaterTemperature != nil && nb.WaterTemperature != nil {
		cmp("waterTemperature", *na.WaterTemperature, *nb.WaterTemperature)
	} else if (na.WaterTemperature == nil) != (nb.WaterTemperature == nil) {
		out = append(out, "waterTemperature: added/removed")
	}

	n := max(len(na.Phases), len(nb.Phases))
	for i := 0; i < n; i++ {
		if i >= len(na.Phases) {
			pb := nb.Phases[i]
			out = append(out, fmt.Sprintf("phase %d: added (%s →%g %s, %s %gs)", i+1, pb.Type, pb.Target.End, unitOf(pb.Type), pb.Target.Curve, pb.Target.Time/1000))
			continue
		}
		if i >= len(nb.Phases) {
			pa := na.Phases[i]
			out = append(out, fmt.Sprintf("phase %d: removed (%s →%g %s)", i+1, pa.Type, pa.Target.End, unitOf(pa.Type)))
			continue
		}
		pa, pb := na.Phases[i], nb.Phases[i]
		pfx := fmt.Sprintf("phase %d", i+1)
		if pa.Type != pb.Type {
			cmp(pfx+".type", pa.Type, pb.Type)
		}
		cmp(pfx+".target.start", ptrF(pa.Target.Start), ptrF(pb.Target.Start))
		cmp(pfx+".target.end", pa.Target.End, pb.Target.End)
		cmp(pfx+".target.curve", pa.Target.Curve, pb.Target.Curve)
		if pa.Target.Time != pb.Target.Time {
			cmp(pfx+".target.time", fmt.Sprintf("%gs", pa.Target.Time/1000), fmt.Sprintf("%gs", pb.Target.Time/1000))
		}
		cmp(pfx+".target.adaptive", ptrB(pa.Target.Adaptive), ptrB(pb.Target.Adaptive))
		cmp(pfx+".restriction", ptrF(pa.Restriction), ptrF(pb.Restriction))
		diffStops(pfx+".stopConditions", pa.StopConditions, pb.StopConditions, &out)
	}
	diffStops("globalStops", na.GlobalStopConditions, nb.GlobalStopConditions, &out)
	if len(out) == 0 {
		out = append(out, "profiles are identical")
	}
	for i := range out {
		out[i] = profile.Printable(out[i])
	}
	return out
}

func diffStops(pfx string, a, b profile.StopConditions, out *[]string) {
	c := func(name string, va, vb *float64) {
		if fmt.Sprint(ptrF(va)) != fmt.Sprint(ptrF(vb)) {
			*out = append(*out, fmt.Sprintf("%s.%s: %s → %s", pfx, name, ptrF(va), ptrF(vb)))
		}
	}
	c("pressureAbove", a.PressureAbove, b.PressureAbove)
	c("pressureBelow", a.PressureBelow, b.PressureBelow)
	c("flowAbove", a.FlowAbove, b.FlowAbove)
	c("flowBelow", a.FlowBelow, b.FlowBelow)
	c("waterPumpedInPhase", a.WaterPumpedInPhase, b.WaterPumpedInPhase)
	c("waterPumped", a.WaterPumped, b.WaterPumped)
	c("weight", a.Weight, b.Weight)
	if fmt.Sprint(ptrMs(a.Time)) != fmt.Sprint(ptrMs(b.Time)) {
		*out = append(*out, fmt.Sprintf("%s.time: %s → %s", pfx, ptrMs(a.Time), ptrMs(b.Time)))
	}
}

func ptrF(f *float64) string {
	if f == nil {
		return "—"
	}
	return fmt.Sprintf("%g", *f)
}

func ptrMs(i *float64) string {
	if i == nil {
		return "—"
	}
	return fmt.Sprintf("%gms", *i)
}

func ptrB(b *bool) string {
	if b == nil {
		return "—"
	}
	return fmt.Sprint(*b)
}
