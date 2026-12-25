// Package validate checks profiles against the JSON schema (structural) and a
// set of semantic rules the schema cannot express (from firmware validation
// strings and the web editor's behavior).
package validate

import (
	"encoding/json"
	"fmt"

	"github.com/theverything/beanpounder-bp/internal/profile"
	"github.com/theverything/beanpounder-bp/schema"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// DeviceLimitBytes is the controller's profile size cap (serializer constant A=3967).
const DeviceLimitBytes = 3967

// MaxQRChars is the single-QR payload cap enforced by the web editor.
const MaxQRChars = 3391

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
		collectSchemaIssues(verr.BasicOutput(), &res.Issues)
	}

	// 2. Semantic lint over the typed struct (skip if schema already failed hard).
	var p profile.Profile
	if err := json.Unmarshal(raw, &p); err == nil && !res.HasErrors() {
		res.Issues = append(res.Issues, lint(p)...)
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
				if ph.Type == "FLOW" && r > 9 {
					add("warn", pfx+"/restriction", fmt.Sprintf("pressure cap %g bar exceeds the editor's 9 bar max", r))
				}
			}
		}

		// Old-app time bug: times <= 0.1 s (100 ms) may be misread by older app versions.
		warnShortTime := func(field string, ms *int64) {
			if ms != nil && *ms > 0 && *ms <= 100 {
				add("warn", field, fmt.Sprintf("time %dms may be misread by older app versions (uses a QR-enabled app)", *ms))
			}
		}
		if ph.Target.Time > 0 && ph.Target.Time <= 100 {
			add("warn", pfx+"/target/time", fmt.Sprintf("time %dms may be misread by older app versions (uses a QR-enabled app)", ph.Target.Time))
		}
		warnShortTime(pfx+"/stopConditions/time", ph.StopConditions.Time)
	}
	if p.GlobalStopConditions.Time != nil && *p.GlobalStopConditions.Time > 0 && *p.GlobalStopConditions.Time <= 100 {
		add("warn", "#/globalStopConditions/time", fmt.Sprintf("time %dms may be misread by older app versions (uses a QR-enabled app)", *p.GlobalStopConditions.Time))
	}

	// Weight stops need a paired scale.
	if p.HasWeightStop() {
		add("warn", "$", "weight-based stops require a working paired scale reading")
	}

	// QR size (payload computed elsewhere; approximate via compressed size check).
	return out
}

// collectSchemaIssues flattens the validator output tree into issues.
func collectSchemaIssues(u *jsonschema.OutputUnit, out *[]Issue) {
	if u == nil {
		return
	}
	if u.Error != nil {
		*out = append(*out, Issue{"error", u.InstanceLocation, u.Error.String()})
		return
	}
	for i := range u.Errors {
		collectSchemaIssues(&u.Errors[i], out)
	}
}
