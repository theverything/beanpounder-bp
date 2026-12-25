// Package qr implements the BeanPounder QR profile transfer format ("BPP v1"):
//
//	"BPP:1:Z:" + Base45(zlib(profile JSON, deflate level 9))
//
// Reverse-engineered 2026-12-24 from beanpounder.com's web editor bundle
// (see docs/SCHEMA.md). The mobile app scans the
// QR and imports it; the controller itself never sees the QR.
package qr

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
	qrcode "github.com/skip2/go-qrcode"
)

// Prefix marks the format: BeanPounder Profile v1, zlib-compressed.
const Prefix = "BPP:1:Z:"

// MaxPayloadChars is the web editor's single-QR cap.
const MaxPayloadChars = 3391

// ecThreshold is the most alphanumeric characters a QR code holds at level H.
const ecThreshold = 1852

const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

// Payload builds the QR text for a profile's JSON bytes.
func Payload(jsonBytes []byte) (string, error) {
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := zw.Write(jsonBytes); err != nil {
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	p := Prefix + Base45(buf.Bytes())
	if len(p) > MaxPayloadChars {
		return "", fmt.Errorf("payload is %d chars; single-QR limit is %d", len(p), MaxPayloadChars)
	}
	return p, nil
}

// Base45 encodes bytes per RFC 9285 (2 bytes -> 3 chars, 1 byte -> 2 chars).
func Base45(data []byte) string {
	var sb strings.Builder
	sb.Grow(len(data)/2*3 + 3)
	for i := 0; i < len(data); i += 2 {
		if i+1 < len(data) {
			val := int(data[i])<<8 | int(data[i+1])
			sb.WriteByte(alphabet[val%45])
			val /= 45
			sb.WriteByte(alphabet[val%45])
			sb.WriteByte(alphabet[val/45])
		} else {
			val := int(data[i])
			sb.WriteByte(alphabet[val%45])
			sb.WriteByte(alphabet[val/45])
		}
	}
	return sb.String()
}

// Base45Decode is the inverse, used for round-trip tests.
func Base45Decode(s string) ([]byte, error) {
	if len(s)%3 == 1 {
		return nil, fmt.Errorf("invalid Base45 length %d", len(s))
	}
	idx := func(c byte) (int, error) {
		i := strings.IndexByte(alphabet, c)
		if i < 0 {
			return 0, fmt.Errorf("invalid Base45 character %q", c)
		}
		return i, nil
	}
	var out []byte
	for i := 0; i < len(s); i += 3 {
		chunk := s[i:min(i+3, len(s))]
		val := 0
		mult := 1
		for k := 0; k < len(chunk); k++ {
			d, err := idx(chunk[k])
			if err != nil {
				return nil, err
			}
			val += d * mult
			mult *= 45
		}
		if len(chunk) == 3 {
			out = append(out, byte(val>>8), byte(val&0xFF))
		} else {
			out = append(out, byte(val))
		}
	}
	return out, nil
}

// DecodePayload reverses Payload (zlib-inflate the Base45 body). Used in tests.
func DecodePayload(payload string) ([]byte, error) {
	if !strings.HasPrefix(payload, Prefix) {
		return nil, fmt.Errorf("missing %q prefix", Prefix)
	}
	comp, err := Base45Decode(payload[len(Prefix):])
	if err != nil {
		return nil, err
	}
	zr, err := zlib.NewReader(bytes.NewReader(comp))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

// PNG renders the payload as a PNG image.
func PNG(payload string, size int) ([]byte, error) {
	return qrcode.Encode(payload, LevelFor(payload), size)
}

// LevelFor picks the error correction level the web editor uses: QR level H
// when the payload fits, M otherwise. This library names level H "Highest";
// its "High" is level Q.
func LevelFor(payload string) qrcode.RecoveryLevel {
	if len(payload) <= ecThreshold {
		return qrcode.Highest
	}
	return qrcode.Medium
}

// LevelName returns the QR error correction level as its standard letter.
func LevelName(payload string) string {
	if LevelFor(payload) == qrcode.Highest {
		return "H"
	}
	return "M"
}

// Terminal renders the payload as half-block text, two modules per character
// cell. Colors are set to black on white so it scans on any theme: scanners
// often reject the light-on-dark code a dark terminal would otherwise show.
// It uses the lowest error correction, because a code on screen cannot get
// damaged and the smaller size is far more likely to fit.
func Terminal(payload string) (string, error) {
	q, err := qrcode.New(payload, qrcode.Low)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimRight(q.ToSmallString(true), "\n"), "\n")
	for i, l := range lines {
		lines[i] = "\x1b[38;5;16;48;5;231m" + l + "\x1b[0m"
	}
	return strings.Join(lines, "\n"), nil
}

// TerminalSize returns the columns and lines a Terminal rendering takes up.
func TerminalSize(rendered string) (cols, lines int) {
	return lipgloss.Size(rendered)
}
