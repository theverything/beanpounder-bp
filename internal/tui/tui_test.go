package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbletea"

	"github.com/theverything/beanpounder-bp/internal/qr"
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

func TestQRRefusesInvalidProfile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.json")
	write := func(end string) {
		t.Helper()
		data := `{"phases":[{"type":"PRESSURE","target":{"end":` + end + `,"curve":"LINEAR","time":4000}}]}`
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("90")
	m := press(New(dir), "g")
	if m.qrPayload != "" || m.qrErr == "" {
		t.Errorf("invalid profile: payload %q, err %q", m.qrPayload, m.qrErr)
	}

	// Fixed on disk: the QR must use the current file, not the loaded copy.
	write("9")
	m = press(pressSpecial(m, tea.KeyEsc), "g")
	if m.qrPayload == "" || m.qrErr != "" {
		t.Errorf("fixed profile: payload %q, err %q", m.qrPayload, m.qrErr)
	}
}

func TestCtrlCQuitsEverywhere(t *testing.T) {
	for _, v := range []view{viewList, viewDetail, viewDiffPick, viewDiff, viewQR, viewNew} {
		for _, help := range []bool{false, true} {
			m := New(testDir(t))
			m.view, m.help = v, help
			_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
			if cmd == nil {
				t.Errorf("view %d (help %v): ctrl+c did not quit", v, help)
			} else if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Errorf("view %d (help %v): ctrl+c did not send quit", v, help)
			}
		}
	}
}

func TestNewCreatesMissingDir(t *testing.T) {
	m := New(filepath.Join(t.TempDir(), "profiles"))
	m = pressSpecial(press(m, "n"), tea.KeyEnter)
	if len(m.items) != 1 {
		t.Errorf("profile not created: %s", m.status)
	}
}

func TestViewEscapesFileNames(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "d\x1b[2J")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := `{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000}}]}`
	if err := os.WriteFile(filepath.Join(dir, "x\x1b[2J.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	check := func(what string, m Model) {
		t.Helper()
		if strings.Contains(m.View(), "\x1b[2J") {
			t.Errorf("%s: raw escape in view", what)
		}
	}
	m := New(dir)
	check("list", m)
	check("diff pick", press(m, "d"))
	check("detail", pressSpecial(m, tea.KeyEnter))
	check("saved QR", press(press(m, "g"), "p"))
	check("empty", New(filepath.Join(dir, "missing")))
	if err := os.Remove(m.items[0].path); err != nil {
		t.Fatal(err)
	}
	check("QR error", press(m, "g"))
}

func TestQRViewFitsOrSaysSo(t *testing.T) {
	resize := func(m Model, w, h int) Model {
		updated, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		return updated.(Model)
	}
	m := press(resize(New(testDir(t)), 40, 20), "g")
	if v := m.View(); strings.Contains(v, "▀") || !strings.Contains(v, "needs a") {
		t.Errorf("small terminal should explain, not draw a clipped code:\n%s", v)
	}
	// Even with the "PNG saved" line, the view must not exceed the size asked for.
	m = press(resize(m, 100, 60), "p")
	v := m.View()
	if !strings.Contains(v, "▀") {
		t.Fatal("large terminal should draw the code")
	}
	code, err := qr.Terminal(m.qrPayload)
	if err != nil {
		t.Fatal(err)
	}
	_, lines := qr.TerminalSize(code)
	if got := strings.Count(v, "\n") + 1; got > lines+qrChromeLines {
		t.Errorf("view is %d lines, more than the %d checked for", got, lines+qrChromeLines)
	}
}

func TestDetailCardsAndScroll(t *testing.T) {
	m := New(testDir(t))
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 8})
	m = pressSpecial(updated.(Model), tea.KeyEnter)
	if strings.Contains(m.View(), "╭") {
		t.Error("detail should open on the graph")
	}
	m = press(m, "c")
	if !strings.Contains(m.View(), "1 PRESSURE") {
		t.Errorf("c should show cards:\n%s", m.View())
	}
	for range 50 {
		m = press(m, "j")
		if got := strings.Count(m.View(), "\n") + 1; got > 8 {
			t.Fatalf("view is %d lines in an 8-line terminal", got)
		}
	}
	if v := m.View(); !strings.Contains(v, "nothing ends the shot") || m.scroll != m.maxScroll() {
		t.Errorf("scrolling should stop at the last line:\n%s", v)
	}
	for range 50 {
		m = press(m, "k")
	}
	if m.scroll != 0 {
		t.Errorf("scroll %d after going back up", m.scroll)
	}
	if m = press(m, "c"); strings.Contains(m.View(), "╭") {
		t.Error("c should switch back to the graph")
	}
}
