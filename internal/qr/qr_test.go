package qr

import (
	"bytes"
	"crypto/rand"
	"testing"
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
