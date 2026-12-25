// Package validate checks profiles against the JSON schema (structural) and a
// set of semantic rules the schema cannot express (from firmware validation
// strings and the web editor's behavior).
package validate

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/theverything/beanpounder-bp/internal/profile"
	"github.com/theverything/beanpounder-bp/schema"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// DeviceLimitBytes is the controller's profile size cap (serializer constant A=3967).
const DeviceLimitBytes = 3967

// MaxQRChars is the single-QR payload cap enforced by the web editor.
const MaxQRChars = 3391

// Target limits. The web editor allows targets up to 9 bar and 10 ml/s; the
// controller's pressure transducer reads up to 12 bar.
const (
	editorMaxBar  = 9.0
	sensorMaxBar  = 12.0
	editorMaxFlow = 10.0
)

type Issue struct {
	Level   string // "error" or "warn"
	Field   string // e.g. "#/phases/1/target"
	Message string
}

type Result struct {
	Issues []Issue
}

func (r Result) HasErrors() bool {
	for _, i := range r.Issues {
		if i.Level == "error" {
			return true
		}
	}
	return false
}

func (r Result) Errors() []Issue   { return r.filter("error") }
func (r Result) Warnings() []Issue { return r.filter("warn") }

func (r Result) filter(level string) []Issue {
	var out []Issue
	for _, i := range r.Issues {
		if i.Level == level {
			out = append(out, i)
		}
	}
	return out
}

var compiled *jsonschema.Schema

func getSchema() (*jsonschema.Schema, error) {
	if compiled != nil {
		return compiled, nil
	}
	var doc any
	if err := json.Unmarshal(schema.Bytes, &doc); err != nil {
		return nil, fmt.Errorf("bad embedded schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("brew-profile.schema.json", doc); err != nil {
		return nil, err
	}
	s, err := c.Compile("brew-profile.schema.json")
	if err != nil {
		return nil, err
	}
	compiled = s
	return s, nil
}

// Validate runs schema + semantic checks on raw JSON bytes and the parsed profile.
func Validate(raw []byte) (Result, error) {
	var res Result

	// 1. Structural: JSON schema over the raw document.
	var instance any
	if err := json.Unmarshal(raw, &instance); err != nil {
		res.Issues = append(res.Issues, Issue{"error", "$", "invalid JSON: " + err.Error()})
		return res, nil
	}
	s, err := getSchema()
	if err != nil {
		return res, err
	}
	if verr, ok := s.Validate(instance).(*jsonschema.ValidationError); ok {
		collectSchemaIssues(verr.DetailedOutput(), &res.Issues)
	}

	// 2. Semantic lint over the typed struct (skip if schema already failed hard).
	var p profile.Profile
	if err := json.Unmarshal(raw, &p); err == nil && !res.HasErrors() {
		res.Issues = append(res.Issues, lint(p)...)
	}
	res.Issues = append(res.Issues, unknownFields(instance)...)
	// Fields and messages can quote keys and values from the file.
	for i := range res.Issues {
		res.Issues[i].Field = profile.Printable(res.Issues[i].Field)
		res.Issues[i].Message = profile.Printable(res.Issues[i].Message)
	}
	return res, nil
}

func lint(p profile.Profile) []Issue {
	var out []Issue
	add := func(level, field, msg string) {
		out = append(out, Issue{level, field, msg})
	}

	// Size limits.
	size := p.SizeBytes()
	if size > DeviceLimitBytes {
		add("error", "$", fmt.Sprintf("profile is %d bytes; device limit is %d", size, DeviceLimitBytes))
	}

	for i, ph := range p.Phases {
		pfx := fmt.Sprintf("#/phases/%d", i)

		checkTarget(add, pfx+"/target/end", ph.Type, ph.Target.End)
		// start -1 means "start from the measured value".
		if ph.Target.Start != nil && *ph.Target.Start != -1 {
			checkTarget(add, pfx+"/target/start", ph.Type, *ph.Target.Start)
		}
		checkStops(add, pfx+"/stopConditions", ph.StopConditions)
		if t := ph.StopConditions.Time; t != nil && *t > 0 && *t < ph.Target.Time && ph.Target.Curve != "INSTANT" {
			add("warn", pfx+"/stopConditions/time", fmt.Sprintf("phase stops at %gms, before its %gms ramp finishes; it never reaches %g", *t, ph.Target.Time, ph.Target.End))
		}

		// INSTANT with nonzero time: the web editor silently rewrites it to LINEAR.
		if ph.Target.Curve == "INSTANT" && ph.Target.Time > 0 {
			add("warn", pfx+"/target", "INSTANT with time>0 — the app may treat this as LINEAR; use time 0 for INSTANT")
		}

		// Adaptive rules (firmware: "adaptive requires a preceding phase and an instant FLOW hold").
		if ph.Target.Adaptive != nil && *ph.Target.Adaptive {
			if ph.Type != "FLOW" {
				add("error", pfx+"/target/adaptive", "adaptive is only valid on FLOW phases")
			}
			if i == 0 {
				add("error", pfx+"/target/adaptive", "adaptive requires a preceding phase")
			}
			if ph.Target.Curve != "INSTANT" {
				add("error", pfx+"/target/adaptive", "adaptive requires an instant hold (curve INSTANT)")
			}
		}

		// Restriction caps (UI: pressure phase caps flow at 10 ml/s; flow phase caps pressure at 9 bar).
		if ph.Restriction != nil {
			r := *ph.Restriction
			if r < 0 {
				add("error", pfx+"/restriction", "restriction cannot be negative")
			} else if r > 0 {
				if ph.Type == "PRESSURE" && r > 10 {
					add("warn", pfx+"/restriction", fmt.Sprintf("flow cap %g ml/s exceeds the editor's 10 ml/s max", r))
				}
				if ph.Type == "FLOW" && r > sensorMaxBar {
					add("error", pfx+"/restriction", fmt.Sprintf("pressure cap %g bar exceeds the %g bar sensor range", r, sensorMaxBar))
				} else if ph.Type == "FLOW" && r > 9 {
					add("warn", pfx+"/restriction", fmt.Sprintf("pressure cap %g bar exceeds the editor's 9 bar max", r))
				}
			}
		}

		// Old-app time bug: times <= 0.1 s (100 ms) may be misread by older app versions.
		warnShortTime := func(field string, ms *float64) {
			if ms != nil && *ms > 0 && *ms <= 100 {
				add("warn", field, fmt.Sprintf("time %gms may be misread by older app versions (uses a QR-enabled app)", *ms))
			}
		}
		if ph.Target.Time > 0 && ph.Target.Time <= 100 {
			add("warn", pfx+"/target/time", fmt.Sprintf("time %gms may be misread by older app versions (uses a QR-enabled app)", ph.Target.Time))
		}
		warnShortTime(pfx+"/stopConditions/time", ph.StopConditions.Time)
	}
	if p.GlobalStopConditions.Time != nil && *p.GlobalStopConditions.Time > 0 && *p.GlobalStopConditions.Time <= 100 {
		add("warn", "#/globalStopConditions/time", fmt.Sprintf("time %gms may be misread by older app versions (uses a QR-enabled app)", *p.GlobalStopConditions.Time))
	}

	checkStops(add, "#/globalStopConditions", p.GlobalStopConditions)
	checkEnding(add, p)

	// Weight stops need a paired scale.
	if p.HasWeightStop() {
		add("warn", "$", "weight-based stops require a working paired scale reading")
	}

	// QR size (payload computed elsewhere; approximate via compressed size check).
	return out
}

type addFunc func(level, field, msg string)

func checkTarget(add addFunc, field, phaseType string, v float64) {
	switch {
	case v < 0:
		add("error", field, fmt.Sprintf("target %g cannot be negative (only start may be -1, for live start)", v))
	case phaseType == "PRESSURE" && v > sensorMaxBar:
		add("error", field, fmt.Sprintf("target %g bar exceeds the %g bar sensor range", v, sensorMaxBar))
	case phaseType == "PRESSURE" && v > editorMaxBar:
		add("warn", field, fmt.Sprintf("target %g bar exceeds the editor's %g bar max", v, editorMaxBar))
	case phaseType == "FLOW" && v > editorMaxFlow:
		add("error", field, fmt.Sprintf("target %g ml/s exceeds the editor's %g ml/s max", v, editorMaxFlow))
	}
}

func checkStops(add addFunc, field string, s profile.StopConditions) {
	for _, c := range []struct {
		name string
		v    *float64
	}{
		{"time", s.Time},
		{"pressureAbove", s.PressureAbove},
		{"pressureBelow", s.PressureBelow},
		{"flowAbove", s.FlowAbove},
		{"flowBelow", s.FlowBelow},
		{"waterPumpedInPhase", s.WaterPumpedInPhase},
		{"waterPumped", s.WaterPumped},
		{"weight", s.Weight},
	} {
		if c.v != nil && *c.v < 0 {
			add("error", field+"/"+c.name, fmt.Sprintf("stop value %g cannot be negative", *c.v))
		}
	}
}

// anySet reports whether any value is a usable stop. The web editor treats 0
// as unset, so it does not count.
func anySet(vs ...*float64) bool {
	for _, v := range vs {
		if v != nil && *v > 0 {
			return true
		}
	}
	return false
}

// hasBackstop reports a stop that is always reached while the pump runs. Weight
// depends on the scale, and pressure/flow thresholds may never be crossed.
func hasBackstop(s profile.StopConditions) bool {
	return anySet(s.Time, s.WaterPumped, s.WaterPumpedInPhase)
}

func hasAnyStop(s profile.StopConditions) bool {
	return hasBackstop(s) || anySet(s.Weight, s.PressureAbove, s.PressureBelow, s.FlowAbove, s.FlowBelow)
}

// checkEnding warns about phases that cannot advance and shots that may not end.
func checkEnding(add addFunc, p profile.Profile) {
	last := len(p.Phases) - 1
	for i, ph := range p.Phases {
		if i < last && !hasAnyStop(ph.StopConditions) {
			add("warn", fmt.Sprintf("#/phases/%d/stopConditions", i), "no stop condition, so this phase may never advance to the next one")
		}
	}

	if hasBackstop(p.GlobalStopConditions) {
		return
	}
	for i, ph := range p.Phases {
		if hasBackstop(ph.StopConditions) {
			continue
		}
		if hasAnyStop(ph.StopConditions) || hasAnyStop(p.GlobalStopConditions) {
			add("warn", "#/globalStopConditions", fmt.Sprintf("the shot can get stuck in phase %d if its weight, pressure or flow stop is never reached; add a global time stop", i+1))
		} else {
			add("warn", "#/globalStopConditions", fmt.Sprintf("nothing ends the shot once phase %d starts; add a global time stop or stop it by hand", i+1))
		}
		return
	}
}

// unknownFields warns about keys the format does not define. They are allowed by
// the schema, but bp drops them when it re-encodes a profile, so a misspelled
// "restriction" would silently vanish. Unknown stop conditions are schema errors.
//
// A known key in the wrong case ("Curve") is an error: Go's JSON decoder matches
// keys case-insensitively, so its value would be used without the schema, which
// is case-sensitive, ever checking it.
func unknownFields(doc any) []Issue {
	var out []Issue
	check := func(path string, v any, known ...string) map[string]any {
		obj, _ := v.(map[string]any)
		for _, k := range slices.Sorted(maps.Keys(obj)) {
			if slices.Contains(known, k) {
				continue
			}
			if j := slices.IndexFunc(known, func(name string) bool { return strings.EqualFold(name, k) }); j >= 0 {
				out = append(out, Issue{"error", path + "/" + k, fmt.Sprintf("wrong case; use %q", known[j])})
			} else {
				out = append(out, Issue{"warn", path + "/" + k, "unknown field (misspelled?); bp ignores it and leaves it out of QR codes"})
			}
		}
		return obj
	}
	root := check("#", doc, "name", "phases", "globalStopConditions", "waterTemperature", "profileKey")
	phases, _ := root["phases"].([]any)
	for i, ph := range phases {
		pfx := fmt.Sprintf("#/phases/%d", i)
		obj := check(pfx, ph, "type", "target", "restriction", "stopConditions")
		check(pfx+"/target", obj["target"], "start", "end", "curve", "time", "adaptive")
	}
	return out
}

// collectSchemaIssues flattens the validator output tree into issues.
func collectSchemaIssues(u *jsonschema.OutputUnit, out *[]Issue) {
	if u == nil {
		return
	}
	// Only the leaves of the detailed tree say what is actually wrong.
	if len(u.Errors) > 0 {
		for i := range u.Errors {
			collectSchemaIssues(&u.Errors[i], out)
		}
		return
	}
	if u.Error != nil {
		*out = append(*out, Issue{"error", "#" + u.InstanceLocation, u.Error.String()})
	}
}
