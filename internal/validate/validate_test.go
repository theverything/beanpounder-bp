package validate

import (
	"strings"
	"testing"

	"github.com/theverything/beanpounder-bp/templates"
)

func TestTemplatesValidate(t *testing.T) {
	for _, name := range templates.Names() {
		raw, err := templates.Get(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		result, err := Validate(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if result.HasErrors() {
			t.Errorf("%s has errors: %+v", name, result.Errors())
		}
	}
}

func TestInvalidType(t *testing.T) {
	raw := []byte(`{"phases":[{"type":"BOGUS","target":{"end":3,"curve":"INSTANT","time":0}}]}`)
	result, err := Validate(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !result.HasErrors() {
		t.Error("expected schema error for bad type")
	}
}

func TestNoPhases(t *testing.T) {
	raw := []byte(`{"phases":[]}`)
	result, _ := Validate(raw)
	if !result.HasErrors() {
		t.Error("expected error for empty phases")
	}
}

func TestAdaptiveRules(t *testing.T) {
	// adaptive on a PRESSURE phase -> error
	raw := []byte(`{"phases":[
		{"type":"PRESSURE","target":{"end":3,"curve":"INSTANT","time":0}},
		{"type":"PRESSURE","target":{"end":9,"curve":"INSTANT","time":0,"adaptive":true}}
	]}`)
	result, _ := Validate(raw)
	if !result.HasErrors() {
		t.Error("expected error: adaptive on PRESSURE")
	}

	// adaptive on first phase -> error
	raw = []byte(`{"phases":[
		{"type":"FLOW","target":{"end":2,"curve":"INSTANT","time":0,"adaptive":true}}
	]}`)
	result, _ = Validate(raw)
	if !result.HasErrors() {
		t.Error("expected error: adaptive without preceding phase")
	}

	// adaptive with non-INSTANT curve -> error
	raw = []byte(`{"phases":[
		{"type":"PRESSURE","target":{"end":3,"curve":"INSTANT","time":0}},
		{"type":"FLOW","target":{"end":2,"curve":"LINEAR","time":5000,"adaptive":true}}
	]}`)
	result, _ = Validate(raw)
	if !result.HasErrors() {
		t.Error("expected error: adaptive requires INSTANT hold")
	}

	// valid adaptive -> no error
	raw = []byte(`{"phases":[
		{"type":"PRESSURE","target":{"end":3,"curve":"INSTANT","time":0}},
		{"type":"FLOW","target":{"end":2,"curve":"INSTANT","time":5000,"adaptive":true}}
	]}`)
	result, _ = Validate(raw)
	if result.HasErrors() {
		t.Errorf("valid adaptive flagged: %+v", result.Errors())
	}
}

func TestInstantWithTimeWarns(t *testing.T) {
	raw := []byte(`{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"INSTANT","time":3000}}]}`)
	result, _ := Validate(raw)
	if result.HasErrors() {
		t.Fatal("unexpected errors")
	}
	if len(result.Warnings()) == 0 {
		t.Error("expected warning for INSTANT with time>0")
	}
}

func TestRestrictionCapWarns(t *testing.T) {
	raw := []byte(`{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000},"restriction":11}]}`)
	result, _ := Validate(raw)
	if len(result.Warnings()) == 0 {
		t.Error("expected warning for flow cap > 10 ml/s")
	}
	raw = []byte(`{"phases":[{"type":"FLOW","target":{"end":2,"curve":"LINEAR","time":4000},"restriction":9.5}]}`)
	result, _ = Validate(raw)
	if len(result.Warnings()) == 0 {
		t.Error("expected warning for pressure cap > 9 bar")
	}
}

func TestShortTimeWarns(t *testing.T) {
	raw := []byte(`{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":50},"stopConditions":{"time":80}}]}`)
	result, _ := Validate(raw)
	warnings := 0
	for _, w := range result.Warnings() {
		if strings.Contains(w.Message, "older app") {
			warnings++
		}
	}
	if warnings < 2 {
		t.Errorf("expected 2 short-time warnings, got %d", warnings)
	}
}

func TestWeightStopWarns(t *testing.T) {
	raw := []byte(`{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000},"stopConditions":{"weight":36}}]}`)
	result, _ := Validate(raw)
	found := false
	for _, w := range result.Warnings() {
		if strings.Contains(w.Message, "paired scale") {
			found = true
		}
	}
	if !found {
		t.Error("expected weight-stop warning")
	}
}

func TestSizeLimit(t *testing.T) {
	longName := strings.Repeat("x", DeviceLimitBytes+100)
	raw := []byte(`{"name":"` + longName + `","phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000}}]}`)
	result, _ := Validate(raw)
	if !result.HasErrors() {
		t.Error("expected size error over device limit")
	}
}
