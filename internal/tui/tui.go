// Package tui implements the interactive bubbletea browser for profiles.
package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/theverything/beanpounder-bp/internal/profile"
	"github.com/theverything/beanpounder-bp/internal/qr"
	"github.com/theverything/beanpounder-bp/internal/render"
	"github.com/theverything/beanpounder-bp/internal/validate"
	"github.com/theverything/beanpounder-bp/templates"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type view int

const (
	viewList view = iota
	viewDetail
	viewDiffPick
	viewDiff
	viewQR
	viewNew
)

type item struct {
	path   string
	name   string
	p      *profile.Profile
	result validate.Result
}

type Model struct {
	dir    string
	items  []item
	view   view
	cursor int

	diffFirst int // index into items, -1 when unset
	status    string
	help      bool
	width     int
	height    int

	// detail state
	cards  bool // show phase cards instead of the summary and curve
	scroll int  // first body line shown

	// QR state
	qrPayload string
	qrPNGPath string
	qrErr     string

	// new-menu state
	templates      []string
	templateCursor int
}

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("208"))
	cursorStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	warnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
)

// New creates the program's model. dir is the profiles directory.
func New(dir string) Model {
	m := Model{dir: dir, diffFirst: -1, templates: templates.Names()}
	m.reload()
	return m
}

func (m *Model) reload() {
	m.items = nil
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		m.status = err.Error()
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(m.dir, e.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var p profile.Profile
		if err := json.Unmarshal(raw, &p); err != nil {
			continue // not a profile; skip
		}
		name := p.Name
		if name == "" {
			name = strings.TrimSuffix(e.Name(), ".json")
		}
		result, _ := validate.Validate(raw)
		m.items = append(m.items, item{path: path, name: profile.Printable(name), p: &p, result: result})
	}
	if m.cursor >= len(m.items) {
		m.cursor = max(0, len(m.items)-1)
	}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = ws.Width, ws.Height
		return m, nil
	}
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	key := km.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}

	if m.help {
		m.help = false
		return m, nil
	}

	switch m.view {
	case viewList:
		return m.updateList(key)
	case viewDetail:
		return m.updateDetail(key)
	case viewDiffPick:
		return m.updateDiffPick(key)
	case viewDiff:
		if key == "esc" || key == "q" {
			m.view = viewList
		}
		return m, nil
	case viewQR:
		return m.updateQR(key)
	case viewNew:
		return m.updateNew(key)
	}
	return m, nil
}

func (m Model) updateList(key string) (tea.Model, tea.Cmd) {
	m.status = ""
	switch key {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.items)-1 {
			m.cursor++
		}
	case "enter":
		if len(m.items) > 0 {
			m.view = viewDetail
			m.scroll = 0
		}
	case "v":
		var bad int
		for i := range m.items {
			raw, err := os.ReadFile(m.items[i].path)
			if err != nil {
				continue
			}
			m.items[i].result, _ = validate.Validate(raw)
			if m.items[i].result.HasErrors() {
				bad++
			}
		}
		m.status = fmt.Sprintf("validated %d profiles, %d with errors", len(m.items), bad)
	case "d":
		if len(m.items) == 0 {
			m.status = "no profiles"
			break
		}
		m.diffFirst = m.cursor
		m.view = viewDiffPick
		m.status = fmt.Sprintf("diff: pick a second profile (now: %s)", m.items[m.cursor].name)
	case "g":
		if len(m.items) > 0 {
			m.genQR(m.cursor)
			m.view = viewQR
		}
	case "n":
		m.templateCursor = 0
		m.view = viewNew
	case "r":
		m.reload()
		m.status = "reloaded"
	case "?":
		m.help = true
	case "q", "esc":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) updateDetail(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "q":
		m.view = viewList
	case "c":
		m.cards = !m.cards
		m.scroll = 0
	case "up", "k":
		m.scrollBy(-1)
	case "down", "j":
		m.scrollBy(1)
	case "pgup":
		m.scrollBy(-m.detailHeight())
	case "pgdown", " ":
		m.scrollBy(m.detailHeight())
	case "g":
		m.genQR(m.cursor)
		m.view = viewQR
	case "v":
		raw, err := os.ReadFile(m.items[m.cursor].path)
		if err == nil {
			m.items[m.cursor].result, _ = validate.Validate(raw)
		}
	}
	return m, nil
}

// detailHeight is how many body lines fit between the header and footer.
func (m Model) detailHeight() int {
	return max(1, m.height-2)
}

// maxScroll is the scroll position that puts the last detail line at the bottom.
func (m Model) maxScroll() int {
	if m.height <= 0 {
		return 0 // size not known yet: draw everything
	}
	return max(0, len(m.detailLines())-m.detailHeight())
}

func (m *Model) scrollBy(n int) {
	limit := m.maxScroll()
	m.scroll = max(0, min(min(m.scroll, limit)+n, limit))
}

func (m Model) detailLines() []string {
	return strings.Split(strings.TrimRight(m.detailView(), "\n"), "\n")
}

// detailWindow is the part of the detail view that fits on screen.
func (m Model) detailWindow() string {
	lines := m.detailLines()
	if m.height > 0 {
		lines = lines[min(m.scroll, m.maxScroll()):] // a resize can shrink the limit
		lines = lines[:min(len(lines), m.detailHeight())]
	}
	return strings.Join(lines, "\n")
}

func (m Model) updateDiffPick(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.items)-1 {
			m.cursor++
		}
	case "enter":
		if m.cursor != m.diffFirst {
			m.view = viewDiff
		} else {
			m.status = "pick a different profile"
		}
	case "esc":
		m.view = viewList
		m.diffFirst = -1
	}
	return m, nil
}

func (m Model) updateQR(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "q":
		m.view = viewList
	case "p":
		if m.qrPayload == "" {
			break
		}
		name := "profile"
		if len(m.items) > 0 {
			name = slugify(m.items[m.cursor].name)
		}
		out := filepath.Join(m.dir, name+"-qr.png")
		if err := m.savePNG(out); err != nil {
			m.status = err.Error()
		} else {
			m.qrPNGPath = out
			m.status = "saved " + out
		}
	}
	return m, nil
}

func (m Model) updateNew(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.templateCursor > 0 {
			m.templateCursor--
		}
	case "down", "j":
		if m.templateCursor < len(m.templates)-1 {
			m.templateCursor++
		}
	case "enter":
		name := m.templates[m.templateCursor]
		data, err := templates.Get(name)
		if err != nil {
			m.status = err.Error()
			break
		}
		out := filepath.Join(m.dir, name+".json")
		if _, err := os.Stat(out); err == nil {
			m.status = out + " already exists"
			break
		}
		if err := os.MkdirAll(m.dir, 0o755); err != nil {
			m.status = err.Error()
			break
		}
		if err := os.WriteFile(out, data, 0o644); err != nil {
			m.status = err.Error()
			break
		}
		m.reload()
		m.status = "created " + out
		m.view = viewList
	case "esc":
		m.view = viewList
	}
	return m, nil
}

// qrChromeLines is the most lines the QR view draws around the code: header,
// hint, "PNG saved", the blank after it, and footer.
const qrChromeLines = 5

// genQR builds the QR payload from the file as it is on disk now, and refuses
// profiles with validation errors, like `bp qr`.
func (m *Model) genQR(i int) {
	m.qrErr, m.qrPayload, m.qrPNGPath = "", "", ""
	it := &m.items[i]
	data, err := os.ReadFile(it.path)
	if err != nil {
		m.qrErr = err.Error()
		return
	}
	var p profile.Profile
	if err := json.Unmarshal(data, &p); err != nil {
		m.qrErr = err.Error()
		return
	}
	result, err := validate.Validate(data)
	if err != nil {
		m.qrErr = err.Error()
		return
	}
	it.p, it.result = &p, result
	if result.HasErrors() {
		m.qrErr = "profile has errors; fix before sharing"
		return
	}
	raw, err := p.Marshal()
	if err != nil {
		m.qrErr = err.Error()
		return
	}
	payload, err := qr.Payload(raw)
	if err != nil {
		m.qrErr = err.Error()
		return
	}
	m.qrPayload = payload
}

func (m *Model) savePNG(path string) error {
	data, err := qr.PNG(m.qrPayload, 512)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (m Model) View() string {
	var sections []string
	sections = append(sections, m.header())

	switch m.view {
	case viewList:
		sections = append(sections, m.listView())
	case viewDetail:
		sections = append(sections, m.detailWindow())
	case viewDiffPick:
		sections = append(sections, m.listView(), dimStyle.Render("enter: compare with first · esc: cancel"))
	case viewDiff:
		sections = append(sections, m.diffView())
	case viewQR:
		sections = append(sections, m.qrView())
	case viewNew:
		sections = append(sections, m.newView())
	}

	if m.help {
		sections = append(sections, m.helpView())
	}
	sections = append(sections, m.footer())
	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}

func (m Model) header() string {
	count := len(m.items)
	errCount := 0
	for _, it := range m.items {
		if it.result.HasErrors() {
			errCount++
		}
	}
	return titleStyle.Render(fmt.Sprintf("bp — %s (%d profiles, %d with errors)", profile.Printable(m.dir), count, errCount))
}

func (m Model) listView() string {
	if len(m.items) == 0 {
		return dimStyle.Render("no profiles in " + profile.Printable(m.dir) + " — press n to create one from a template")
	}
	var b strings.Builder
	for i, it := range m.items {
		mark := " "
		name := it.name
		line := fmt.Sprintf("%s %s", mark, name)
		if it.result.HasErrors() {
			line += " " + errStyle.Render("✗ errors")
		} else if len(it.result.Warnings()) > 0 {
			line += " " + warnStyle.Render(fmt.Sprintf("△ %d warnings", len(it.result.Warnings())))
		} else {
			line += " " + okStyle.Render("✓")
		}
		if i == m.cursor {
			line = cursorStyle.Render("❯ ") + lipgloss.NewStyle().Bold(true).Render(strings.TrimPrefix(line, "  "))
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func (m Model) detailView() string {
	if len(m.items) == 0 {
		return ""
	}
	it := m.items[m.cursor]
	var b strings.Builder
	b.WriteString(titleStyle.Render(it.name) + dimStyle.Render("  "+profile.Printable(it.path)) + "\n")

	w := m.width
	if w <= 0 {
		w = 80
	}
	if m.cards {
		b.WriteString(render.Cards(it.p, w) + "\n")
	} else {
		b.WriteString(render.Summary(it.p) + "\n")
		b.WriteString(render.Curve(it.p, min(w, 100), 14) + "\n")
	}

	if len(it.result.Issues) == 0 {
		b.WriteString(okStyle.Render("valid — no issues") + "\n")
	} else {
		for _, iss := range it.result.Issues {
			style := warnStyle
			if iss.Level == "error" {
				style = errStyle
			}
			fmt.Fprintf(&b, "  %s [%s] %s: %s\n", style.Render(iss.Level), iss.Field, "", iss.Message)
		}
	}
	return b.String()
}

func (m Model) diffView() string {
	if m.diffFirst < 0 || m.diffFirst >= len(m.items) || m.cursor >= len(m.items) {
		return ""
	}
	a, b := m.items[m.diffFirst], m.items[m.cursor]
	lines := render.Diff(a.p, b.p)
	var out strings.Builder
	out.WriteString(titleStyle.Render(fmt.Sprintf("diff: %s → %s", a.name, b.name)) + "\n")
	for _, l := range lines {
		out.WriteString("  " + l + "\n")
	}
	return out.String()
}

func (m Model) qrView() string {
	var b strings.Builder
	if m.qrErr != "" {
		b.WriteString(errStyle.Render("QR error: "+profile.Printable(m.qrErr)) + "\n")
		return b.String()
	}
	code, err := qr.Terminal(m.qrPayload)
	if err != nil {
		b.WriteString(errStyle.Render("QR error: "+err.Error()) + "\n")
		return b.String()
	}
	cols, lines := qr.TerminalSize(code)
	lines += qrChromeLines
	if m.width > 0 && (m.width < cols || m.height < lines) {
		// A clipped code cannot be scanned, so say so instead of drawing it.
		b.WriteString(warnStyle.Render(fmt.Sprintf("the QR code needs a %d×%d terminal; this one is %d×%d", cols, lines, m.width, m.height)) + "\n")
		b.WriteString("enlarge the window or zoom out, or press p to save a PNG\n")
	} else {
		b.WriteString(dimStyle.Render("scan in the Bean Pounder app (profile → Scan QR) · p: save PNG") + "\n")
		b.WriteString(code + "\n")
	}
	if m.qrPNGPath != "" {
		b.WriteString(okStyle.Render("PNG saved: "+profile.Printable(m.qrPNGPath)) + "\n")
	}
	return b.String()
}

func (m Model) newView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("new profile from template") + "\n")
	for i, t := range m.templates {
		line := "  " + t
		if i == m.templateCursor {
			line = cursorStyle.Render("❯ " + t)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString(dimStyle.Render("enter: create · esc: cancel") + "\n")
	return b.String()
}

func (m Model) helpView() string {
	keys := []string{
		"↑/↓ j/k  move        enter  open / confirm",
		"v  validate all      d  diff (pick two)   g  QR code",
		"n  new from template r  reload            ?  help",
		"in a profile: c  cards / graph   ↑/↓ pgup/pgdn  scroll",
		"q / esc  quit or back",
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render("help") + "\n")
	for _, k := range keys {
		b.WriteString("  " + k + "\n")
	}
	return b.String()
}

func (m Model) footer() string {
	if m.status != "" {
		return dimStyle.Render(profile.Printable(m.status))
	}
	if m.view == viewList {
		return dimStyle.Render("? help · q quit")
	}
	if m.view == viewDetail {
		other := "cards"
		if m.cards {
			other = "graph"
		}
		hint := "c " + other + " · g QR · esc back"
		if m.maxScroll() > 0 {
			hint = "↑/↓ scroll · " + hint
		}
		return dimStyle.Render(hint)
	}
	return dimStyle.Render("esc back")
}

func slugify(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "profile"
	}
	return out
}

// Run starts the TUI.
func Run(dir string) error {
	p := tea.NewProgram(New(dir))
	_, err := p.Run()
	return err
}
