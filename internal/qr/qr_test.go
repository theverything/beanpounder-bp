package qr

import (
	"bytes"
	"crypto/rand"
	"os"
	"strings"
	"testing"

	qrcode "github.com/skip2/go-qrcode"
)

func TestBase45RoundTrip(t *testing.T) {
	cases := [][]byte{
		{},
		{0x00},
		{0x00, 0x00},
		{0xFF},
		{0x01, 0x02, 0x03},
		bytes.Repeat([]byte{0xAB}, 100),
	}
	for _, c := range cases {
		enc := Base45(c)
		dec, err := Base45Decode(enc)
		if err != nil {
			t.Fatalf("decode %v: %v", c, err)
		}
		if !bytes.Equal(dec, c) {
			t.Fatalf("round-trip mismatch: got %v want %v", dec, c)
		}
	}
}

func TestBase45Known(t *testing.T) {
	// two zero bytes -> three '0' chars; one zero byte -> two '0' chars
	if got := Base45([]byte{0, 0}); got != "000" {
		t.Errorf("Base45({0,0}) = %q, want 000", got)
	}
	if got := Base45([]byte{0}); got != "00" {
		t.Errorf("Base45({0}) = %q, want 00", got)
	}
}

func TestPayloadRoundTrip(t *testing.T) {
	original := []byte(`{"name":"test","phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000},"restriction":0,"stopConditions":{}}],"globalStopConditions":{}}`)
	payload, err := Payload(original)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) <= len(Prefix) {
		t.Fatal("payload too short")
	}
	decoded, err := DecodePayload(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, original) {
		t.Fatalf("payload round-trip mismatch:\n got %s\nwant %s", decoded, original)
	}
}

func TestPayloadCompressionShrinks(t *testing.T) {
	original := []byte(`{"name":"x","phases":[` +
		repeatPhase(20) + `],"globalStopConditions":{"weight":36}}`)
	payload, err := Payload(original)
	if err != nil {
		t.Fatal(err)
	}
	// Base45 inflates by ~3/2; zlib should still make the payload smaller than the JSON.
	if len(payload) >= len(original) {
		t.Errorf("payload %d chars not smaller than JSON %d bytes", len(payload), len(original))
	}
}

func TestPayloadTooLong(t *testing.T) {
	// Incompressible data: zlib can't shrink it, so the payload exceeds the cap.
	huge := make([]byte, MaxPayloadChars*2)
	if _, err := rand.Read(huge); err != nil {
		t.Fatal(err)
	}
	if _, err := Payload(huge); err == nil {
		t.Error("expected error for oversized payload")
	}
}

func repeatPhase(n int) string {
	phase := `{"type":"PRESSURE","target":{"start":1,"end":2,"curve":"LINEAR","time":1000},"restriction":0,"stopConditions":{}},`
	s := ""
	for i := 0; i < n; i++ {
		s += phase
	}
	// trim trailing comma
	return s[:len(s)-1]
}

func TestLevelMatchesWebEditor(t *testing.T) {
	raw, err := os.ReadFile("../../templates/gentle-rise.json")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := Payload(raw)
	if err != nil {
		t.Fatal(err)
	}
	q, err := qrcode.New(payload, LevelFor(payload))
	if err != nil {
		t.Fatal(err)
	}
	// The web editor makes a version 16 code at level H for this profile.
	if q.VersionNumber != 16 || LevelName(payload) != "H" {
		t.Errorf("version %d level %s, want 16 H", q.VersionNumber, LevelName(payload))
	}
}

func TestLargestPayloadsFit(t *testing.T) {
	for _, c := range []struct {
		n     int
		level string
	}{{ecThreshold, "H"}, {ecThreshold + 1, "M"}, {MaxPayloadChars, "M"}} {
		payload := Prefix + strings.Repeat("A1", c.n)[:c.n-len(Prefix)]
		if got := LevelName(payload); got != c.level {
			t.Errorf("%d chars: level %s, want %s", c.n, got, c.level)
		}
		if _, err := PNG(payload, 512); err != nil {
			t.Errorf("%d chars: %v", c.n, err)
		}
	}
}

func TestTerminalIsBlackOnWhiteAndCompact(t *testing.T) {
	payload := Prefix + strings.Repeat("A1", 200)[:391-len(Prefix)] // a typical profile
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
