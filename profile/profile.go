// Package profile models the BeanPounder brew profile JSON (device / "Gaggiuino JSON").
// Times are milliseconds in device files; they are held as float64 so files that
// use fractional seconds can be read and converted without loss. See schema/brew-profile.schema.json and the notes in
// docs/SCHEMA.md for the format.
package profile

import (
	"encoding/json"
	"fmt"
	"math"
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
	Time     float64  `json:"time"`
	Adaptive *bool    `json:"adaptive,omitempty"`
}

type StopConditions struct {
	Time               *float64 `json:"time,omitempty"`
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

// Parse reads a profile from JSON. Unknown fields are ignored; use
// validate.Validate to report them.
func Parse(data []byte) (*Profile, error) {
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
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

// nominalHoldMs is the length drawn for a hold that nothing in the profile times.
const nominalHoldMs = 5000

// PhaseDurations estimates how long each phase lasts, in ms. A time stop gives
// the phase's longest possible run; the last phase otherwise runs to the global
// time stop. Phases with neither count as their ramp, or a nominal hold.
// Nothing runs past the global time stop. bounded is true when the total is a
// real upper limit rather than a guess.
func (p *Profile) PhaseDurations() (durations []float64, bounded bool) {
	isSet := func(v *float64) bool { return v != nil && *v > 0 }
	limit := math.Inf(1)
	if isSet(p.GlobalStopConditions.Time) {
		limit = *p.GlobalStopConditions.Time
	}
	bounded = true
	elapsed := 0.0
	for i, ph := range p.Phases {
		var d float64
		switch {
		case isSet(ph.StopConditions.Time):
			d = *ph.StopConditions.Time
		case i == len(p.Phases)-1 && !math.IsInf(limit, 1):
			d = limit - elapsed
		default:
			bounded = false
			d = ph.Target.Time
			if d <= 0 {
				d = nominalHoldMs
			}
		}
		d = max(0, min(d, limit-elapsed))
		durations = append(durations, d)
		elapsed += d
	}
	return durations, bounded
}

// MaxDuration returns the longest the shot can run, in ms, or false when no
// time stop limits it.
func (p *Profile) MaxDuration() (float64, bool) {
	durations, bounded := p.PhaseDurations()
	if bounded {
		return sum(durations), true
	}
	if t := p.GlobalStopConditions.Time; t != nil && *t > 0 {
		return *t, true
	}
	return 0, false
}

// EstimatedDuration returns the shot length as "up to N s", or as a guess when
// nothing limits it.
func (p *Profile) EstimatedDuration() string {
	if ms, ok := p.MaxDuration(); ok {
		return fmt.Sprintf("up to %g s", ms/1000)
	}
	durations, _ := p.PhaseDurations()
	return fmt.Sprintf("no limit (about %g s)", sum(durations)/1000)
}

func sum(values []float64) float64 {
	total := 0.0
	for _, v := range values {
		total += v
	}
	return total
}

// MaxDose returns the scale weight, in g, that ends the shot, or false when none
// does. Stops use the whole shot's weight, so one on the last phase ends the
// shot just as the global one does.
func (p *Profile) MaxDose() (float64, bool) {
	stops := []*float64{p.GlobalStopConditions.Weight}
	if n := len(p.Phases); n > 0 {
		stops = append(stops, p.Phases[n-1].StopConditions.Weight)
	}
	dose, ok := 0.0, false
	for _, w := range stops {
		if w != nil && *w > 0 && (!ok || *w < dose) {
			dose, ok = *w, true
		}
	}
	return dose, ok
}

// UnitOf returns the unit of a phase type's target.
func UnitOf(phaseType string) string {
	if phaseType == "FLOW" {
		return "ml/s"
	}
	return "bar"
}

// Peak returns the highest pressure or flow the profile allows: the targets of
// phases that control it and the caps of phases that don't. A phase with no cap
// can go past that, so those are counted. top is 0 when nothing limits it.
func (p *Profile) Peak(phaseType string) (top float64, uncapped int) {
	for _, ph := range p.Phases {
		t := ph.Target
		switch {
		case ph.Type != phaseType:
			if ph.Restriction == nil || *ph.Restriction <= 0 {
				uncapped++
			} else {
				top = max(top, *ph.Restriction)
			}
		case t.Adaptive != nil && *t.Adaptive:
			// Holds the flow already reached, not its target.
		default:
			top = max(top, t.End)
			if t.Start != nil && t.Curve != "INSTANT" {
				top = max(top, *t.Start)
			}
		}
	}
	return top, uncapped
}

// ToSeconds converts all time fields from milliseconds to seconds.
func (p *Profile) ToSeconds() {
	p.mapTimes(func(v float64) float64 { return v / 1000 })
}

// ToMillis converts all time fields from seconds to whole milliseconds, the
// only form the device format allows.
func (p *Profile) ToMillis() {
	p.mapTimes(func(v float64) float64 { return math.Round(v * 1000) })
}

func (p *Profile) mapTimes(f func(float64) float64) {
	apply := func(v *float64) {
		if v != nil {
			*v = f(*v)
		}
	}
	for i := range p.Phases {
		apply(&p.Phases[i].Target.Time)
		apply(p.Phases[i].StopConditions.Time)
	}
	apply(p.GlobalStopConditions.Time)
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
