package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/bubbletea"
)

func testDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	profile := `{"name":"Test One","phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000}}],"globalStopConditions":{}}`
	other := `{"name":"Test Two","phases":[{"type":"PRESSURE","target":{"end":6,"curve":"LINEAR","time":4000}}],"globalStopConditions":{}}`
	if err := os.WriteFile(filepath.Join(dir, "one.json"), []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "two.json"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func press(m Model, key string) Model {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	return updated.(Model)
}

func pressSpecial(m Model, key tea.KeyType) Model {
	updated, _ := m.Update(tea.KeyMsg{Type: key})
	return updated.(Model)
}

func TestNewLoadsProfiles(t *testing.T) {
	m := New(testDir(t))
	if len(m.items) != 2 {
		t.Fatalf("expected 2 profiles, got %d", len(m.items))
	}
}

func TestNavigation(t *testing.T) {
	m := New(testDir(t))
	m = press(m, "j")
	if m.cursor != 1 {
		t.Errorf("cursor after j: %d, want 1", m.cursor)
	}
	m = press(m, "k")
	if m.cursor != 0 {
		t.Errorf("cursor after k: %d, want 0", m.cursor)
	}
}

func TestOpenDetail(t *testing.T) {
	m := New(testDir(t))
	m = pressSpecial(m, tea.KeyEnter)
	if m.view != viewDetail {
		t.Errorf("view after enter: %d, want detail", m.view)
	}
	if v := m.View(); v == "" {
		t.Error("empty detail view")
	}
	m = press(m, "esc")
	if m.view != viewList {
		t.Error("esc should return to list")
	}
}

func TestQRFromList(t *testing.T) {
	m := New(testDir(t))
	m = press(m, "g")
	if m.view != viewQR {
		t.Errorf("view after g: %d, want qr", m.view)
	}
	if m.qrPayload == "" && m.qrErr == "" {
		t.Error("no payload and no error")
	}
	if v := m.View(); v == "" {
		t.Error("empty qr view")
	}
}

func TestDiffFlow(t *testing.T) {
	m := New(testDir(t))
	m = press(m, "d")
	if m.view != viewDiffPick {
		t.Fatalf("view after d: %d, want diffPick", m.view)
	}
	m = press(m, "j")
	m = pressSpecial(m, tea.KeyEnter)
	if m.view != viewDiff {
		t.Errorf("view after enter: %d, want diff", m.view)
	}
	if v := m.View(); v == "" {
		t.Error("empty diff view")
	}
}

func TestNewFromTemplate(t *testing.T) {
	dir := testDir(t)
	m := New(dir)
	m = press(m, "n")
	if m.view != viewNew {
		t.Fatalf("view after n: %d, want new", m.view)
	}
	if len(m.templates) == 0 {
		t.Fatal("no templates")
	}
	m = pressSpecial(m, tea.KeyEnter)
	if m.view != viewList {
		t.Error("should return to list after creating")
	}
	if len(m.items) != 3 {
		t.Errorf("expected 3 profiles after creation, got %d", len(m.items))
	}
}

func TestHelpOverlay(t *testing.T) {
	m := New(testDir(t))
	m = press(m, "?")
	if !m.help {
		t.Error("help not shown")
	}
	if v := m.View(); v == "" {
		t.Error("empty view with help")
	}
	m = press(m, "x") // any key dismisses
	if m.help {
		t.Error("help should dismiss on keypress")
	}
}

func TestWindowSize(t *testing.T) {
	m := New(testDir(t))
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(Model)
	if m.width != 100 || m.height != 30 {
		t.Errorf("size not applied: %dx%d", m.width, m.height)
	}
}
