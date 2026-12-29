// Package termqr draws QR codes in the terminal. It is separate from package qr
// so that importing qr does not pull in terminal libraries.
package termqr

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	qrcode "github.com/skip2/go-qrcode"
)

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
