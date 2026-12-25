package profile

import (
	"encoding/json"
	"testing"

	"github.com/theverything/beanpounder-bp/templates"
)

func TestLoadTemplates(t *testing.T) {
	for _, name := range templates.Names() {
		raw, err := templates.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		var p Profile
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(p.Phases) == 0 {
			t.Errorf("%s: no phases", name)
		}
		if p.TotalRampTimeMs() < 0 {
			t.Errorf("%s: negative total time", name)
		}
	}
}

func TestHasWeightStop(t *testing.T) {
	raw, _ := templates.Get("gentle-rise")
	var p Profile
	json.Unmarshal(raw, &p)
	if !p.HasWeightStop() {
		t.Error("gentle-rise has a global weight stop")
	}
	raw, _ = templates.Get("simple-9bar")
	p = Profile{}
	json.Unmarshal(raw, &p)
	if p.HasWeightStop() {
		t.Error("simple-9bar should have no weight stops")
	}
}

func TestConvertTime(t *testing.T) {
	raw, _ := templates.Get("gentle-rise")
	var p Profile
	json.Unmarshal(raw, &p)
	p.ConvertTime(0.001) // ms -> s
	for i, ph := range p.Phases {
		if ph.Target.Time != gentleRiseTimesMS[i]/1000 {
			t.Errorf("phase %d: time %d after conversion", i, ph.Target.Time)
		}
	}
	p.ConvertTime(1000) // s -> ms back
	for i, ph := range p.Phases {
		if ph.Target.Time != gentleRiseTimesMS[i] {
			t.Errorf("phase %d: time %d not restored", i, ph.Target.Time)
		}
	}
}

// gentle-rise target times in ms
var gentleRiseTimesMS = []int64{0, 5000, 8000}
