package render

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/theverything/beanpounder-bp/internal/profile"
)

const (
	colorBold = "\x1b[1m"

	minCardWidth = 30 // fits "3.1 g pumped (phase)" on one line
	maxCardWidth = 40
	cardGap      = 1
	cardLabel    = 6 // width of the label column inside a card
)

var curveNames = map[string]string{
	"INSTANT":     "instant",
	"LINEAR":      "linear",
	"EASE_IN":     "ease in",
	"EASE_OUT":    "ease out",
	"EASE_IN_OUT": "ease in-out",
}

// Cards renders the profile's settings as one card per phase, read left to
// right, in as many columns as fit in width. Long values wrap, so nothing in
// the profile is cut off.
func Cards(p *profile.Profile, width int) string {
	cols := max(1, (width+cardGap)/(minCardWidth+cardGap))
	w := clamp((width-(cols-1)*cardGap)/cols, minCardWidth, maxCardWidth)

	var b strings.Builder
	b.WriteString(heading(p))
	for i := 0; i < len(p.Phases); i += cols {
		end := min(i+cols, len(p.Phases))
		bodies := make([][]string, 0, cols)
		rows := 0
		for _, ph := range p.Phases[i:end] {
			body := cardBody(ph, w-4)
			bodies = append(bodies, body)
			rows = max(rows, len(body))
		}
		var row []string
		for j, body := range bodies {
			if j > 0 {
				row = append(row, strings.Repeat(" ", cardGap))
			}
			row = append(row, card(i+j+1, p.Phases[i+j].Type, body, w, rows))
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, row...) + "\n")
	}
	b.WriteString(globalStopsLine(p))
	return b.String()
}

// card draws a border in the phase type's color around body, padded to rows.
func card(n int, phaseType string, body []string, w, rows int) string {
	color := colorPressure
	if phaseType == "FLOW" {
		color = colorFlow
	}
	title := lipgloss.NewStyle().MaxWidth(w - 6).Render(fmt.Sprintf("%d %s", n, profile.Printable(phaseType)))
	rule := strings.Repeat("─", w-5-lipgloss.Width(title))

	lines := []string{color + "╭─ " + title + " " + rule + "╮" + colorReset}
	side := color + "│" + colorReset
	for i := range rows {
		text := ""
		if i < len(body) {
			text = body[i]
		}
		pad := strings.Repeat(" ", max(0, w-4-lipgloss.Width(text)))
		lines = append(lines, side+" "+text+pad+" "+side)
	}
	lines = append(lines, color+"╰"+strings.Repeat("─", w-2)+"╯"+colorReset)
	return strings.Join(lines, "\n")
}

// cardBody returns the lines inside a phase's card, each at most w cells wide.
func cardBody(ph profile.Phase, w int) []string {
	wrap := func(s string, w int) []string {
		return strings.Split(lipgloss.NewStyle().Width(w).Render(s), "\n")
	}
	var lines []string
	row := func(label, value string) {
		for i, l := range wrap(value, w-cardLabel) {
			if i > 0 {
				label = ""
			}
			lines = append(lines, fmt.Sprintf("%s%-*s%s%s", colorDim, cardLabel, label, colorReset, l))
		}
	}

	t, unit := ph.Target, unitOf(ph.Type)
	target := fmt.Sprintf("→ %g %s", t.End, unit)
	if t.Start != nil {
		switch *t.Start {
		case -1:
			target = fmt.Sprintf("measured → %g %s", t.End, unit)
		case t.End:
			target = fmt.Sprintf("%g %s", t.End, unit)
		default:
			target = fmt.Sprintf("%g → %g %s", *t.Start, t.End, unit)
		}
	}
	for _, l := range wrap(target, w) {
		lines = append(lines, colorBold+l+colorReset)
	}

	curve, ok := curveNames[t.Curve]
	if !ok {
		curve = profile.Printable(t.Curve)
	}
	if t.Time != 0 || t.Curve != "INSTANT" {
		curve += fmt.Sprintf(", %g s", t.Time/1000)
	}
	row("Curve", curve)
	if t.Adaptive != nil && *t.Adaptive {
		row("Mode", "adaptive (holds measured flow)")
	}

	limit := "none"
	if ph.Restriction != nil && *ph.Restriction > 0 {
		if ph.Type == "FLOW" {
			limit = fmt.Sprintf("press ≤%g bar", *ph.Restriction)
		} else {
			limit = fmt.Sprintf("flow ≤%g ml/s", *ph.Restriction)
		}
	}
	row("Cap", limit)

	stops := stopParts(ph.StopConditions)
	if len(stops) == 0 {
		row("Stop", "none")
	}
	for i, s := range stops {
		label := "Stop"
		if i > 0 {
			label = "  or"
		}
		row(label, s)
	}
	return lines
}
