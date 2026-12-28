package render

import (
	"regexp"
	"strings"
	"testing"
)

func TestHeading(t *testing.T) {
	const pressure = `{"type":"PRESSURE","target":{"start":9,"end":6,"curve":"LINEAR","time":1000},"restriction":4,"stopConditions":{"time":10000}}`
	const flow = `{"type":"FLOW","target":{"end":2,"curve":"INSTANT","time":0},"restriction":7,"stopConditions":{"time":5000,"weight":30}}`
	const uncapped = `{"type":"PRESSURE","target":{"start":11,"end":8,"curve":"INSTANT","time":0}}`
	const adaptive = `{"type":"FLOW","target":{"end":9,"curve":"INSTANT","time":0,"adaptive":true},"restriction":7}`
	for _, c := range []struct {
		name, phases, rest string
		want               []string
	}{
		{"phases end first", pressure + "," + flow, `"waterTemperature":93,"globalStopConditions":{"time":40000,"weight":36}`, []string{
			"Duration       up to 15 s (global stop 40 s)", "Dose out       up to 30 g (global stop 36 g)",
			"Peak pressure  9 bar", "Peak flow      4 ml/s", "Water temp     93°C"}},
		{"global stops end it", flow + "," + uncapped, `"globalStopConditions":{"time":40000,"weight":36,"waterPumped":80}`, []string{
			"Duration       up to 40 s", "Dose out       up to 36 g",
			"Peak pressure  8 bar", "Peak flow      2 ml/s (1 phase has no cap)", "Also stops at  80 g pumped (shot)"}},
		{"nothing ends it", uncapped + "," + uncapped, `"globalStopConditions":{}`, []string{
			"Duration       no limit (about 10 s)", "Dose out       no limit", "Peak pressure  8 bar", "Peak flow      no limit"}},
		{"adaptive target is not a peak", pressure + "," + adaptive, `"globalStopConditions":{}`, []string{
			"Duration       no limit (about 15 s)", "Dose out       no limit",
			"Peak pressure  9 bar", "Peak flow      4 ml/s"}},
	} {
		out := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(Heading(parse(t, `{"name":"X","phases":[`+c.phases+`],`+c.rest+`}`)), "")
		if got, want := strings.Split(strings.TrimSpace(out), "\n")[1:], c.want; strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n%s\nwant:\n%s", c.name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
