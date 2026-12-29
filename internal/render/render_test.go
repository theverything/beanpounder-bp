package render

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/theverything/beanpounder-bp/profile"
	"github.com/theverything/beanpounder-bp/templates"
)

func load(t *testing.T, name string) *profile.Profile {
	t.Helper()
	raw, err := templates.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	var p profile.Profile
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return &p
}

func TestDiffIdentical(t *testing.T) {
	a := load(t, "gentle-rise")
	b := load(t, "gentle-rise")
	lines := profile.Diff(a, b)
	if len(lines) != 1 || !strings.Contains(lines[0], "identical") {
		t.Errorf("expected identical, got %v", lines)
	}
}

func TestDiffDetectsChange(t *testing.T) {
	a := load(t, "gentle-rise")
	b := load(t, "gentle-rise")
	end := 8.0
	b.Phases[1].Target.End = end
	lines := profile.Diff(a, b)
	found := false
	for _, l := range lines {
		if strings.Contains(l, "phase 2.target.end") && strings.Contains(l, "9") && strings.Contains(l, "8") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected end change in diff, got %v", lines)
	}
}

func TestCurveNoPanic(t *testing.T) {
	p := load(t, "gentle-rise")
	out := Curve(p, 60, 12)
	if out == "" {
		t.Error("empty curve")
	}
	// tiny window still renders
	if Curve(p, 5, 2) == "" {
		t.Error("empty curve at tiny size")
	}
}

func parse(t *testing.T, raw string) *profile.Profile {
	t.Helper()
	var p profile.Profile
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return &p
}

// plainCurve renders without color codes, as rows of cells below the phase numbers.
func plainCurve(p *profile.Profile, w, h int) [][]rune {
	s := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(Curve(p, w, h), "")
	var rows [][]rune
	for _, l := range strings.Split(s, "\n")[1 : h+1] {
		rows = append(rows, []rune(l))
	}
	return rows
}

func TestCurveDrawsHoldsAndCapsPerPhase(t *testing.T) {
	// 10 s at 6 bar capped at 2 ml/s, then 10 s at 12 bar with no cap.
	p := parse(t, `{"phases":[
		{"type":"PRESSURE","target":{"end":6,"curve":"INSTANT","time":0},"restriction":2,"stopConditions":{"time":10000}},
		{"type":"PRESSURE","target":{"end":12,"curve":"INSTANT","time":0},"stopConditions":{"time":10000}}
	]}`)
	rows := plainCurve(p, 41, 13) // one row per bar, 0.5 s per column
	for x := 0; x < 20; x++ {
		if rows[6][x] != '●' {
			t.Fatalf("6 bar hold missing at column %d: %s", x, string(rows[6]))
		}
	}
	for x := 20; x < 41; x++ {
		if rows[0][x] != '●' {
			t.Fatalf("12 bar hold missing at column %d: %s", x, string(rows[0]))
		}
	}
	capCells := 0
	for y := range rows {
		for x, c := range rows[y] {
			if c == '┄' {
				capCells++
				if x > 20 {
					t.Errorf("cap drawn at column %d, outside its phase", x)
				}
			}
		}
	}
	if capCells == 0 {
		t.Error("cap not drawn")
	}
}

func TestDiffSmallTimeChange(t *testing.T) {
	a, b := load(t, "gentle-rise"), load(t, "gentle-rise")
	a.Phases[1].Target.Time, b.Phases[1].Target.Time = 4010, 4040
	lines := profile.Diff(a, b)
	if len(lines) != 1 || lines[0] != "phase 2.target.time: 4.01s → 4.04s" {
		t.Errorf("got %v", lines)
	}
}

func TestOutputEscapesControlCharacters(t *testing.T) {
	a := parse(t, `{"name":"a\u001b[2J","phases":[{"type":"P\u001b[2J","target":{"end":9,"curve":"L\u001b[2J","time":4000}}]}`)
	b := parse(t, `{"name":"b\u009b","phases":[]}`)
	out := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(Heading(a), "") + strings.Join(profile.Diff(a, b), "\n") + strings.Join(profile.Diff(b, a), "\n")
	if strings.ContainsAny(out, "\x1b\u009b") {
		t.Errorf("raw escape in output: %q", out)
	}
}

func TestCurveNumbersPhases(t *testing.T) {
	phase := func(ms string) string {
		return `{"type":"PRESSURE","target":{"end":9,"curve":"INSTANT","time":0},"stopConditions":{"time":` + ms + `}}`
	}
	// Phase 3 starts right after phase 2, so its number has no room.
	p := parse(t, `{"phases":[`+strings.Join([]string{phase("10000"), phase("1000"), phase("10000"), phase("10000")}, ",")+`]}`)
	out := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(Curve(p, 32, 8), "")
	row, _, _ := strings.Cut(out, "\n")
	if want := "1         2          4"; row != want {
		t.Errorf("phase numbers %q, want %q", row, want)
	}
}
