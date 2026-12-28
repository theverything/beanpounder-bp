package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// runCLI runs a command and returns its exit code and stdout.
func runCLI(t *testing.T, args ...string) (int, string) {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = old }()
	code := run(args)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return code, string(out)
}

func TestSplitCommand(t *testing.T) {
	cases := []struct {
		args []string
		cmd  string
		rest []string
	}{
		{nil, "tui", nil},
		{[]string{"--dir", "x"}, "tui", []string{"--dir", "x"}},
		{[]string{"--help"}, "help", nil},
		{[]string{"-h"}, "help", nil},
		{[]string{"--version"}, "version", nil},
		{[]string{"version"}, "version", nil},
		{[]string{"show", "a.json"}, "show", []string{"a.json"}},
	}
	for _, c := range cases {
		cmd, rest := splitCommand(c.args)
		if cmd != c.cmd || !slices.Equal(rest, c.rest) {
			t.Errorf("%v → %q %v, want %q %v", c.args, cmd, rest, c.cmd, c.rest)
		}
	}
}

func TestExitCodes(t *testing.T) {
	const good = "../../templates/simple-9bar.json"
	for _, c := range []struct {
		want int
		args []string
	}{
		{0, []string{"validate", good}},
		{0, []string{"diff", good, good}},
		{0, []string{"show", good}},
		{1, []string{"show", "missing.json"}},
		{1, []string{"validate", "missing.json"}},
		{2, []string{"validate"}},
		{2, []string{"diff", good}},
		{2, []string{"convert", good, "--to", "hours"}},
		{2, []string{"skill", "--install"}},
		{2, []string{"bogus"}},
	} {
		if got, _ := runCLI(t, c.args...); got != c.want {
			t.Errorf("bp %v: exit %d, want %d", c.args, got, c.want)
		}
	}
}

func TestValidateJSONReportsUnreadableFiles(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	type report struct {
		File   string
		Valid  bool
		Issues []jsonIssue
	}

	code, out := runCLI(t, "validate", "--json", bad)
	var one report
	if err := json.Unmarshal([]byte(out), &one); err != nil {
		t.Fatalf("%v in %q", err, out)
	}
	if code != 1 || one.File != bad || one.Valid || len(one.Issues) != 1 {
		t.Errorf("exit %d, report %+v", code, one)
	}

	_, out = runCLI(t, "validate", "--json", bad, "missing.json", "../../templates/simple-9bar.json")
	var many []report
	if err := json.Unmarshal([]byte(out), &many); err != nil {
		t.Fatalf("%v in %q", err, out)
	}
	if len(many) != 3 || many[1].Valid || !many[2].Valid || many[2].Issues == nil {
		t.Errorf("reports %+v", many)
	}
}

func TestValidateEscapesFileNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x\x1b[2J.json")
	data, err := os.ReadFile("../../templates/simple-9bar.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := runCLI(t, "validate", path); code != 0 || strings.Contains(out, "\x1b") {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestVersion(t *testing.T) {
	for _, arg := range []string{"version", "--version"} {
		code, out := runCLI(t, arg)
		if fields := strings.Fields(out); code != 0 || len(fields) != 2 || fields[0] != "bp" {
			t.Errorf("bp %s: exit %d, output %q", arg, code, out)
		}
	}
}

func TestShowOrder(t *testing.T) {
	// This profile has no backstop, so it validates with a warning.
	path := filepath.Join(t.TempDir(), "x.json")
	data := `{"name":"X","phases":[{"type":"PRESSURE","target":{"end":9,"curve":"LINEAR","time":4000}}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	_, out := runCLI(t, "show", path)
	last := -1
	for _, part := range []string{"Dose out", "Issues", "[warn]", "legend:", "1 PRESSURE"} {
		at := strings.Index(out, part)
		if at <= last {
			t.Errorf("%q missing or out of order in:\n%s", part, out)
		}
		last = at
	}
}
