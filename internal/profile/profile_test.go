package profile

import (
	"encoding/json"
	"slices"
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

func TestConvertTimeKeepsFractions(t *testing.T) {
	const ms = `{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4500},"stopConditions":{"time":500}}],"globalStopConditions":{"time":30001}}`
	const sec = `{"phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4.5},"stopConditions":{"time":0.5}}],"globalStopConditions":{"time":30.001}}`
	var p Profile
	if err := json.Unmarshal([]byte(ms), &p); err != nil {
		t.Fatal(err)
	}
	p.ToSeconds()
	if got, _ := p.Marshal(); string(got) != sec {
		t.Errorf("ToSeconds:\n got %s\nwant %s", got, sec)
	}

	p = Profile{}
	if err := json.Unmarshal([]byte(sec), &p); err != nil {
		t.Fatal(err)
	}
	p.ToMillis()
	if got, _ := p.Marshal(); string(got) != ms {
		t.Errorf("ToMillis:\n got %s\nwant %s", got, ms)
	}
}

func TestPhaseDurations(t *testing.T) {
	hold := func(stops string) string {
		return `{"type":"PRESSURE","target":{"end":9,"curve":"INSTANT","time":0},"stopConditions":` + stops + `}`
	}
	ramp := func(stops string) string {
		return `{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000},"stopConditions":` + stops + `}`
	}
	cases := []struct {
		name, phases, global string
		want                 []float64
		label                string
	}{
		{"hold uses its time stop", ramp(`{"time":4000}`) + "," + hold(`{"time":15000}`), `{}`, []float64{4000, 15000}, "up to 19 s"},
		{"time stop cuts ramp", ramp(`{"time":1000}`), `{}`, []float64{1000}, "up to 1 s"},
		{"last phase runs to global stop", ramp(`{"time":4000}`) + "," + hold(`{}`), `{"time":30000}`, []float64{4000, 26000}, "up to 30 s"},
		{"global stop caps phases", hold(`{"time":20000}`) + "," + hold(`{"time":20000}`) + "," + hold(`{"time":5000}`), `{"time":30000}`, []float64{20000, 10000, 0}, "up to 30 s"},
		{"untimed is a guess", hold(`{"weight":3}`) + "," + ramp(`{}`), `{"weight":36}`, []float64{5000, 4000}, "no limit (about 9 s)"},
		{"global stop limits a guess", ramp(`{}`) + "," + hold(`{"time":1000}`), `{"time":30000}`, []float64{4000, 1000}, "up to 30 s"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var p Profile
			if err := json.Unmarshal([]byte(`{"phases":[`+c.phases+`],"globalStopConditions":`+c.global+`}`), &p); err != nil {
				t.Fatal(err)
			}
			if got, _ := p.PhaseDurations(); !slices.Equal(got, c.want) {
				t.Errorf("durations = %v, want %v", got, c.want)
			}
			if got := p.EstimatedDuration(); got != c.label {
				t.Errorf("label = %q, want %q", got, c.label)
			}
		})
	}
}
