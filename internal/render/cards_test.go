package render

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func plainCards(t *testing.T, raw string, width int) string {
	t.Helper()
	return regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(Cards(parse(t, raw), width), "")
}

const cardsProfile = `{"name":"X","waterTemperature":93,"phases":[
	{"type":"PRESSURE","target":{"start":3,"end":9,"curve":"EASE_IN_OUT","time":4500},"restriction":6,"stopConditions":{"time":10000,"weight":4}},
	{"type":"FLOW","target":{"start":-1,"end":2,"curve":"LINEAR","time":1000},"restriction":8,"stopConditions":{"waterPumpedInPhase":100.25}},
	{"type":"FLOW","target":{"start":2,"end":2,"curve":"INSTANT","time":0,"adaptive":true}}],
	"globalStopConditions":{"weight":36}}`

func TestCardsShowEverySetting(t *testing.T) {
	out := plainCards(t, cardsProfile, 92)
	for _, want := range []string{
		"93°C", "1 PRESSURE", "3 → 9 bar", "ease in-out, 4.5 s", "flow ≤6 ml/s", "time 10 s", "or  4 g weight",
		"2 FLOW", "measured → 2 ml/s", "press ≤8 bar", "100.25 g pumped",
		"3 FLOW", "adaptive", "Stop  none", "Global stops: 36 g weight",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestCardsLayout(t *testing.T) {
	for _, c := range []struct{ width, cols int }{{10, 1}, {30, 1}, {60, 1}, {61, 2}, {92, 3}, {200, 3}} {
		out := plainCards(t, cardsProfile, c.width)
		first := true
		for _, l := range strings.Split(out, "\n") {
			if !strings.ContainsAny(l, "╭│╰") {
				continue
			}
			if first && strings.Count(l, "╭") != c.cols {
				t.Errorf("width %d: %d columns, want %d", c.width, strings.Count(l, "╭"), c.cols)
			}
			first = false
			if w := lipgloss.Width(l); w > max(c.width, minCardWidth) {
				t.Errorf("width %d: line is %d wide: %q", c.width, w, l)
			}
		}
	}
}

func TestCardsHandleInvalidText(t *testing.T) {
	long := strings.Repeat("Z", 80)
	p := parse(t, `{"phases":[{"type":"`+long+`","target":{"end":1,"curve":"\u001b[2J`+long+`","time":0}}]}`)
	out := Cards(p, 40)
	if strings.Contains(out, "\x1b[2J") {
		t.Error("raw escape in cards")
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.ContainsAny(l, "╭│╰") && lipgloss.Width(l) != 40 {
			t.Errorf("ragged card line: %q", l)
		}
	}
}
