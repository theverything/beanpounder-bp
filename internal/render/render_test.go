package render

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/theverything/beanpounder-bp/internal/profile"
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
	lines := Diff(a, b)
	if len(lines) != 1 || !strings.Contains(lines[0], "identical") {
		t.Errorf("expected identical, got %v", lines)
	}
}

func TestDiffDetectsChange(t *testing.T) {
	a := load(t, "gentle-rise")
	b := load(t, "gentle-rise")
	end := 8.0
	b.Phases[1].Target.End = end
	lines := Diff(a, b)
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

func TestSummary(t *testing.T) {
	p := load(t, "gentle-rise")
	s := Summary(p)
	if !strings.Contains(s, "Gentle rise") {
		t.Error("summary missing name")
	}
	if !strings.Contains(s, "3 phases") {
		t.Error("summary missing phase count")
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
