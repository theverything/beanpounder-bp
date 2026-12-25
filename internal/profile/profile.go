// Package profile models the BeanPounder brew profile JSON (device / "Gaggiuino JSON").
// Times are milliseconds. See ../schema/brew-profile.schema.json and the notes in
// ../brew-profile-schema.md for the format.
package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type Profile struct {
	Name                 string         `json:"name,omitempty"`
	Phases               []Phase        `json:"phases"`
	GlobalStopConditions StopConditions `json:"globalStopConditions,omitempty"`
	WaterTemperature     *float64       `json:"waterTemperature,omitempty"`
	ProfileKey           string         `json:"profileKey,omitempty"`
}

type Phase struct {
	Type           string         `json:"type"`
	Target         Target         `json:"target"`
	Restriction    *float64       `json:"restriction,omitempty"`
	StopConditions StopConditions `json:"stopConditions,omitempty"`
}

type Target struct {
	Start    *float64 `json:"start,omitempty"`
	End      float64  `json:"end"`
	Curve    string   `json:"curve"`
	Time     int64    `json:"time"`
	Adaptive *bool    `json:"adaptive,omitempty"`
}

type StopConditions struct {
	Time               *int64   `json:"time,omitempty"`
	PressureAbove      *float64 `json:"pressureAbove,omitempty"`
	PressureBelow      *float64 `json:"pressureBelow,omitempty"`
	FlowAbove          *float64 `json:"flowAbove,omitempty"`
	FlowBelow          *float64 `json:"flowBelow,omitempty"`
	WaterPumpedInPhase *float64 `json:"waterPumpedInPhase,omitempty"`
	WaterPumped        *float64 `json:"waterPumped,omitempty"`
	Weight             *float64 `json:"weight,omitempty"`
}

// Load reads and strictly parses a profile file.
func Load(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Profile
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &p, nil
}

// LoadRaw reads a file without field checking (for schema validation of the raw JSON).
func LoadRaw(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// Marshal renders the profile as compact JSON.
func (p *Profile) Marshal() ([]byte, error) {
	return json.Marshal(p)
}

// MarshalPretty renders the profile as indented JSON.
func (p *Profile) MarshalPretty() ([]byte, error) {
	return json.MarshalIndent(p, "", "  ")
}

// SizeBytes returns the compact JSON size in bytes. The device limit is 3967
// (measured against their spaced JSON.stringify output; compact is marginally
// smaller, so this is a close proxy).
func (p *Profile) SizeBytes() int {
	b, err := p.Marshal()
	if err != nil {
		return -1
	}
	return len(b)
}

// Normalize fills defaults so two profiles can be compared field-by-field.
// Mirrors the web editor's serializer: restriction defaults to 0, stopConditions
// to {}, target end/curve/time default to 0/INSTANT/0.
func (p *Profile) Normalize() Profile {
	out := Profile{
		Name:                 p.Name,
		GlobalStopConditions: p.GlobalStopConditions,
		WaterTemperature:     p.WaterTemperature,
		ProfileKey:           p.ProfileKey,
	}
	for _, ph := range p.Phases {
		// value-type StopConditions compare equal whether written as {} or omitted,
		// so no normalization is needed for diff.
		np := Phase{
			Type:           ph.Type,
			Target:         ph.Target,
			StopConditions: ph.StopConditions,
		}
		if ph.Target.Start == nil && ph.Target.Curve == "INSTANT" && ph.Target.Time == 0 {
			np.Target.Start = &[]float64{0}[0]
		}
		r := 0.0
		if ph.Restriction != nil {
			r = *ph.Restriction
		}
		np.Restriction = &r
		out.Phases = append(out.Phases, np)
	}
	return out
}

// TotalRampTimeMs sums phase ramp durations (an estimate; stop conditions can end
// phases early).
func (p *Profile) TotalRampTimeMs() int64 {
	var total int64
	for _, ph := range p.Phases {
		total += ph.Target.Time
	}
	return total
}

// EstimatedDuration returns the profile duration with a friendly label.
func (p *Profile) EstimatedDuration() string {
	ms := p.TotalRampTimeMs()
	return fmt.Sprintf("%.1f s", float64(ms)/1000)
}

// ConvertTime scales all time fields by factor (1000 for ms->s is 0.001).
func (p *Profile) ConvertTime(factor float64) {
	scale := func(v *int64) *int64 {
		if v == nil {
			return nil
		}
		n := int64(float64(*v) * factor)
		return &n
	}
	for i := range p.Phases {
		p.Phases[i].Target.Time = *scale(&p.Phases[i].Target.Time)
		p.Phases[i].StopConditions.Time = scale(p.Phases[i].StopConditions.Time)
	}
	p.GlobalStopConditions.Time = scale(p.GlobalStopConditions.Time)
}

// HasWeightStop reports whether any stop depends on a scale weight reading.
func (p *Profile) HasWeightStop() bool {
	if p.GlobalStopConditions.Weight != nil && *p.GlobalStopConditions.Weight > 0 {
		return true
	}
	for _, ph := range p.Phases {
		if ph.StopConditions.Weight != nil && *ph.StopConditions.Weight > 0 {
			return true
		}
	}
	return false
}
