// Package render produces human-readable output: shot-level settings, an ANSI
// curve preview, and phase cards.
package render

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/theverything/beanpounder-bp/profile"
)

const (
	colorPressure = "\x1b[38;5;208m" // orange, like the web editor
	colorFlow     = "\x1b[38;5;39m"  // blue
	colorDim      = "\x1b[2m"
	colorReset    = "\x1b[0m"
)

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
// A row above the plot numbers the phases, skipping any too narrow to label.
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
	var labels strings.Builder
	labelEnd := 0 // cells written to labels
	for i, ph := range p.Phases {
		dur := durations[i]
		if dur <= 0 {
			continue // the global time stop ends the shot before this phase
		}
		x0, x1 := xOf(acc), xOf(acc+dur)

		num := strconv.Itoa(i + 1)
		if (labelEnd == 0 || x0 > labelEnd) && x0+len(num) <= width {
			color := colorPressure
			if ph.Type == "FLOW" {
				color = colorFlow
			}
			labels.WriteString(strings.Repeat(" ", x0-labelEnd) + color + num + colorReset)
			labelEnd = x0 + len(num)
		}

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
	b.WriteString(labels.String() + "\n")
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
