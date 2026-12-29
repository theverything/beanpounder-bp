package termqr

import (
	"strings"
	"testing"

	"github.com/theverything/beanpounder-bp/qr"
)

func TestTerminalIsBlackOnWhiteAndCompact(t *testing.T) {
	payload := qr.Prefix + strings.Repeat("A1", 200)[:391-len(qr.Prefix)] // a typical profile
	code, err := Terminal(payload)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range strings.Split(code, "\n") {
		if !strings.HasPrefix(l, "\x1b[38;5;16;48;5;231m") || !strings.HasSuffix(l, "\x1b[0m") {
			t.Fatalf("line %d does not set and reset its colors: %q", i, l)
		}
	}
	if cols, lines := TerminalSize(code); cols > 80 || lines > 40 {
		t.Errorf("code is %dx%d, want at most 80x40", cols, lines)
	}
}
