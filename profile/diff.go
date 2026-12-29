package profile

import "fmt"

// Diff returns human-readable differences between two profiles (normalized).
func Diff(a, b *Profile) []string {
	na, nb := a.Normalize(), b.Normalize()
	var out []string
	cmp := func(field string, va, vb any) {
		if fmt.Sprint(va) != fmt.Sprint(vb) {
			out = append(out, fmt.Sprintf("%s: %v → %v", field, va, vb))
		}
	}
	if na.Name != nb.Name {
		cmp("name", na.Name, nb.Name)
	}
	if na.WaterTemperature != nil && nb.WaterTemperature != nil {
		cmp("waterTemperature", *na.WaterTemperature, *nb.WaterTemperature)
	} else if (na.WaterTemperature == nil) != (nb.WaterTemperature == nil) {
		out = append(out, "waterTemperature: added/removed")
	}

	n := max(len(na.Phases), len(nb.Phases))
	for i := 0; i < n; i++ {
		if i >= len(na.Phases) {
			pb := nb.Phases[i]
			out = append(out, fmt.Sprintf("phase %d: added (%s →%g %s, %s %gs)", i+1, pb.Type, pb.Target.End, UnitOf(pb.Type), pb.Target.Curve, pb.Target.Time/1000))
			continue
		}
		if i >= len(nb.Phases) {
			pa := na.Phases[i]
			out = append(out, fmt.Sprintf("phase %d: removed (%s →%g %s)", i+1, pa.Type, pa.Target.End, UnitOf(pa.Type)))
			continue
		}
		pa, pb := na.Phases[i], nb.Phases[i]
		pfx := fmt.Sprintf("phase %d", i+1)
		if pa.Type != pb.Type {
			cmp(pfx+".type", pa.Type, pb.Type)
		}
		cmp(pfx+".target.start", ptrF(pa.Target.Start), ptrF(pb.Target.Start))
		cmp(pfx+".target.end", pa.Target.End, pb.Target.End)
		cmp(pfx+".target.curve", pa.Target.Curve, pb.Target.Curve)
		if pa.Target.Time != pb.Target.Time {
			cmp(pfx+".target.time", fmt.Sprintf("%gs", pa.Target.Time/1000), fmt.Sprintf("%gs", pb.Target.Time/1000))
		}
		cmp(pfx+".target.adaptive", ptrB(pa.Target.Adaptive), ptrB(pb.Target.Adaptive))
		cmp(pfx+".restriction", ptrF(pa.Restriction), ptrF(pb.Restriction))
		diffStops(pfx+".stopConditions", pa.StopConditions, pb.StopConditions, &out)
	}
	diffStops("globalStops", na.GlobalStopConditions, nb.GlobalStopConditions, &out)
	if len(out) == 0 {
		out = append(out, "profiles are identical")
	}
	for i := range out {
		out[i] = Printable(out[i])
	}
	return out
}

func diffStops(pfx string, a, b StopConditions, out *[]string) {
	c := func(name string, va, vb *float64) {
		if fmt.Sprint(ptrF(va)) != fmt.Sprint(ptrF(vb)) {
			*out = append(*out, fmt.Sprintf("%s.%s: %s → %s", pfx, name, ptrF(va), ptrF(vb)))
		}
	}
	c("pressureAbove", a.PressureAbove, b.PressureAbove)
	c("pressureBelow", a.PressureBelow, b.PressureBelow)
	c("flowAbove", a.FlowAbove, b.FlowAbove)
	c("flowBelow", a.FlowBelow, b.FlowBelow)
	c("waterPumpedInPhase", a.WaterPumpedInPhase, b.WaterPumpedInPhase)
	c("waterPumped", a.WaterPumped, b.WaterPumped)
	c("weight", a.Weight, b.Weight)
	if fmt.Sprint(ptrMs(a.Time)) != fmt.Sprint(ptrMs(b.Time)) {
		*out = append(*out, fmt.Sprintf("%s.time: %s → %s", pfx, ptrMs(a.Time), ptrMs(b.Time)))
	}
}

func ptrF(f *float64) string {
	if f == nil {
		return "—"
	}
	return fmt.Sprintf("%g", *f)
}

func ptrMs(i *float64) string {
	if i == nil {
		return "—"
	}
	return fmt.Sprintf("%gms", *i)
}

func ptrB(b *bool) string {
	if b == nil {
		return "—"
	}
	return fmt.Sprint(*b)
}
