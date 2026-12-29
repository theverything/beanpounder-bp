package validate

import (
	"strings"
	"sync"
	"testing"
	"unicode"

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

func issuesFor(t *testing.T, raw string) Result {
	t.Helper()
	result, err := Validate([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func hasIssue(issues []Issue, field, text string) bool {
	for _, i := range issues {
		if i.Field == field && strings.Contains(i.Message, text) {
			return true
		}
	}
	return false
}

func TestValueLimits(t *testing.T) {
	cases := []struct {
		name, phase, field, level string // level "" = no issue on field
	}{
		{"end too high", `{"type":"PRESSURE","target":{"end":90,"curve":"LINEAR","time":4000}}`, "/target/end", "error"},
		{"start too high", `{"type":"PRESSURE","target":{"start":500,"end":9,"curve":"LINEAR","time":4000}}`, "/target/start", "error"},
		{"above editor max", `{"type":"PRESSURE","target":{"end":10,"curve":"LINEAR","time":4000}}`, "/target/end", "warn"},
		{"9 bar", `{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000}}`, "/target/end", ""},
		{"negative flow", `{"type":"FLOW","target":{"end":-5,"curve":"LINEAR","time":4000}}`, "/target/end", "error"},
		{"flow too high", `{"type":"FLOW","target":{"end":11,"curve":"LINEAR","time":4000}}`, "/target/end", "error"},
		{"live start", `{"type":"PRESSURE","target":{"start":-1,"end":9,"curve":"LINEAR","time":4000}}`, "/target/start", ""},
		{"end -1", `{"type":"PRESSURE","target":{"end":-1,"curve":"LINEAR","time":4000}}`, "/target/end", "error"},
		{"negative weight", `{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000},"stopConditions":{"weight":-3}}`, "/stopConditions/weight", "error"},
		{"pressure cap too high", `{"type":"FLOW","target":{"end":2,"curve":"LINEAR","time":4000},"restriction":50}`, "/restriction", "error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := issuesFor(t, `{"phases":[`+c.phase+`],"globalStopConditions":{"time":30000}}`)
			field := "#/phases/0" + c.field
			if got := hasIssue(r.Errors(), field, ""); got != (c.level == "error") {
				t.Errorf("error on %s = %v: %+v", field, got, r.Issues)
			}
			if got := hasIssue(r.Warnings(), field, ""); got != (c.level == "warn") {
				t.Errorf("warning on %s = %v: %+v", field, got, r.Issues)
			}
		})
	}
	if r := issuesFor(t, `{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000}}],"globalStopConditions":{"weight":-1}}`); !r.HasErrors() {
		t.Error("expected error for negative global weight")
	}
}

func TestUnknownFieldsWarn(t *testing.T) {
	r := issuesFor(t, `{"nmae":"x","phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000,"strat":3},"restrction":2}],"globalStopConditions":{"time":30000}}`)
	for _, f := range []string{"#/nmae", "#/phases/0/restrction", "#/phases/0/target/strat"} {
		if !hasIssue(r.Warnings(), f, "unknown field") {
			t.Errorf("no warning for %s: %+v", f, r.Issues)
		}
	}
	r = issuesFor(t, `{"name":"x","profileKey":"k","waterTemperature":93,"phases":[{"type":"PRESSURE","target":{"start":3,"end":9,"curve":"LINEAR","time":4000},"restriction":2,"stopConditions":{}}],"globalStopConditions":{"time":30000}}`)
	if len(r.Issues) != 0 {
		t.Errorf("known fields flagged: %+v", r.Issues)
	}
}

func TestEndingWarnings(t *testing.T) {
	phase := func(stops string) string {
		return `{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000},"stopConditions":` + stops + `}`
	}
	cases := []struct {
		name, phases, global string
		field, text          string // empty text = no warnings at all
	}{
		{"no stops", phase(`{}`), `{}`, "#/globalStopConditions", "nothing ends the shot"},
		{"zero is unset", phase(`{"time":0}`), `{"time":0}`, "#/globalStopConditions", "nothing ends the shot"},
		{"weight only", phase(`{}`), `{"weight":36}`, "#/globalStopConditions", "stuck in phase 1"},
		{"middle phase stuck", phase(`{}`) + "," + phase(`{}`), `{"time":30000}`, "#/phases/0/stopConditions", "never advance"},
		{"cut ramp", phase(`{"time":2000}`), `{"time":30000}`, "#/phases/0/stopConditions/time", "before its 4000ms ramp"},
		{"global time", phase(`{}`), `{"time":30000}`, "", ""},
		{"every phase timed", phase(`{"time":5000}`) + "," + phase(`{"waterPumpedInPhase":30}`), `{}`, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := issuesFor(t, `{"phases":[`+c.phases+`],"globalStopConditions":`+c.global+`}`)
			if r.HasErrors() {
				t.Fatalf("unexpected errors: %+v", r.Errors())
			}
			if c.text == "" {
				if len(r.Issues) != 0 {
					t.Errorf("unexpected warnings: %+v", r.Issues)
				}
			} else if !hasIssue(r.Warnings(), c.field, c.text) {
				t.Errorf("missing %q on %s: %+v", c.text, c.field, r.Issues)
			}
		})
	}
}

func TestSchemaErrorSaysWhy(t *testing.T) {
	// A file in seconds: fractional times are not valid in the device format.
	r := issuesFor(t, `{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4.5}}]}`)
	if !hasIssue(r.Errors(), "#/phases/0/target/time", "integer") {
		t.Errorf("unhelpful schema error: %+v", r.Issues)
	}
}

func TestWrongCaseKeysAreErrors(t *testing.T) {
	r := issuesFor(t, `{"Name":"x","phases":[{"type":"PRESSURE","Type":"NOPE","target":{"end":9,"curve":"LINEAR","Curve":"BOGUS","time":4000}}],"globalStopConditions":{"time":30000}}`)
	for _, f := range []string{"#/Name", "#/phases/0/Type", "#/phases/0/target/Curve"} {
		if !hasIssue(r.Errors(), f, "wrong case") {
			t.Errorf("no error for %s: %+v", f, r.Issues)
		}
	}
}

func TestIssuesHaveNoControlCharacters(t *testing.T) {
	r := issuesFor(t, `{"x\u001b[2J\u009b":1,"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000},"stopConditions":{"y\u001b[2J":1}}]}`)
	if len(r.Issues) < 2 {
		t.Fatalf("expected issues for both keys: %+v", r.Issues)
	}
	for _, i := range r.Issues {
		if strings.ContainsFunc(i.Field+i.Message, unicode.IsControl) {
			t.Errorf("control character in %q", i)
		}
	}
}

// Run with -race: servers validate from many goroutines at once.
func TestValidateConcurrently(t *testing.T) {
	raw := []byte(`{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"INSTANT","time":0}}],"globalStopConditions":{"time":30000}}`)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if res, err := Validate(raw); err != nil || res.HasErrors() {
				t.Errorf("got %v, %v", res, err)
			}
		}()
	}
	wg.Wait()
}
