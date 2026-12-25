// Package render produces human-readable output: summaries, an ANSI curve
// preview, and profile diffs.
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

// Summary renders a compact text summary of a profile.
func Summary(p *profile.Profile) string {
	var b strings.Builder
	name := p.Name
	if name == "" {
		name = "(unnamed)"
	}
	fmt.Fprintf(&b, "%s — %d phases · ~%s · %d bytes\n", name, len(p.Phases), p.EstimatedDuration(), p.SizeBytes())
	if p.WaterTemperature != nil {
		fmt.Fprintf(&b, "water temp: %g°C\n", *p.WaterTemperature)
	}
	for i, ph := range p.Phases {
		fmt.Fprintf(&b, "  %2d. %-8s ", i+1, ph.Type)
		if ph.Target.Start != nil {
			if *ph.Target.Start == -1 {
				fmt.Fprintf(&b, "measured→%g %s  ", ph.Target.End, unitOf(ph.Type))
			} else {
				fmt.Fprintf(&b, "%g→%g %s  ", *ph.Target.Start, ph.Target.End, unitOf(ph.Type))
			}
		} else {
			fmt.Fprintf(&b, "→%g %s  ", ph.Target.End, unitOf(ph.Type))
		}
		fmt.Fprintf(&b, "%-12s %.1fs", ph.Target.Curve, float64(ph.Target.Time)/1000)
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
	if hasStops(p.GlobalStopConditions) {
		fmt.Fprintf(&b, "Global stops: %s\n", stopsString(p.GlobalStopConditions))
	} else {
		b.WriteString("Global stops: none (manual finish)\n")
	}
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
	var parts []string
	if s.Time != nil {
		parts = append(parts, fmt.Sprintf("time %g s", float64(*s.Time)/1000))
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
	if len(parts) == 0 {
		return "(none)"
	}
	return strings.Join(parts, " or ")
}

// Curve renders an ASCII/ANSI preview of the profile over time. Pressure is
// scaled 0–12 bar (orange), flow 0–10 ml/s (blue); restriction caps are dashed.
// It is an approximation for review, not a device-accurate plot.
func Curve(p *profile.Profile, width, height int) string {
	if width < 20 {
		width = 20
	}
	if height < 8 {
		height = 8
	}
	total := p.TotalRampTimeMs()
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
	xOf := func(ms int64) int {
		return clamp(int(float64(ms)/float64(total)*float64(width-1)), 0, width-1)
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

	prevEnd := 0.0
	acc := int64(0)
	for i, ph := range p.Phases {
		// boundary marker between phases
		if i > 0 {
			x := xOf(acc)
			for y := 0; y < height; y++ {
				if grid[y][x] == 0 && y%2 == 0 {
					grid[y][x] = 3
				}
			}
		}

		start := prevEnd
		if ph.Target.Start != nil && *ph.Target.Start != -1 {
			start = *ph.Target.Start
		}
		isFlow := ph.Type == "FLOW"
		vmax := 12.0
		layer := byte(1)
		if isFlow {
			vmax = 10.0
			layer = 2
		}

		if ph.Target.Time == 0 {
			// INSTANT: vertical jump at the phase boundary
			x := xOf(acc)
			y1, y2 := plot(start, vmax), plot(ph.Target.End, vmax)
			for y := min(y1, y2); y <= max(y1, y2); y++ {
				grid[y][x] = layer
			}
		} else {
			const steps = 60
			for s := 0; s <= steps; s++ {
				t := float64(s) / float64(steps)
				ms := acc + int64(float64(ph.Target.Time)*t)
				v := start + (ph.Target.End-start)*ease(ph.Target.Curve, t)
				grid[plot(v, vmax)][xOf(ms)] = layer
			}
		}

		// restriction cap (dashed line across the grid where empty).
		// A PRESSURE phase's restriction caps flow (blue, 0-10 scale);
		// a FLOW phase's restriction caps pressure (orange, 0-12 scale).
		if ph.Restriction != nil && *ph.Restriction > 0 {
			capLayer := byte(5)
			capMax := 10.0
			if isFlow {
				capLayer = 4
				capMax = 12.0
			}
			y := plot(*ph.Restriction, capMax)
			for x := 0; x < width; x += 2 {
				if grid[y][x] == 0 {
					grid[y][x] = capLayer
				}
			}
		}
		prevEnd = ph.Target.End
		acc += ph.Target.Time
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
		colorDim, float64(total)/1000, colorReset,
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
			out = append(out, fmt.Sprintf("phase %d: added (%s →%g %s, %s %.1fs)", i+1, pb.Type, pb.Target.End, unitOf(pb.Type), pb.Target.Curve, float64(pb.Target.Time)/1000))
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
			cmp(pfx+".target.time", fmt.Sprintf("%.1fs", float64(pa.Target.Time)/1000), fmt.Sprintf("%.1fs", float64(pb.Target.Time)/1000))
		}
		cmp(pfx+".target.adaptive", ptrB(pa.Target.Adaptive), ptrB(pb.Target.Adaptive))
		cmp(pfx+".restriction", ptrF(pa.Restriction), ptrF(pb.Restriction))
		diffStops(pfx+".stopConditions", pa.StopConditions, pb.StopConditions, &out)
	}
	diffStops("globalStops", na.GlobalStopConditions, nb.GlobalStopConditions, &out)
	if len(out) == 0 {
		out = append(out, "profiles are identical")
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
	if fmt.Sprint(ptrI(a.Time)) != fmt.Sprint(ptrI(b.Time)) {
		*out = append(*out, fmt.Sprintf("%s.time: %s → %s", pfx, ptrI(a.Time), ptrI(b.Time)))
	}
}

func ptrF(f *float64) string {
	if f == nil {
		return "—"
	}
	return fmt.Sprintf("%g", *f)
}

func ptrI(i *int64) string {
	if i == nil {
		return "—"
	}
	return fmt.Sprintf("%dms", *i)
}

func ptrB(b *bool) string {
	if b == nil {
		return "—"
	}
	return fmt.Sprint(*b)
}
