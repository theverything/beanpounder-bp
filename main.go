// bp — BeanPounder brew profile tool.
//
// With no arguments it opens an interactive TUI browser. With a subcommand it
// runs non-interactively so agents and scripts can drive it.
//
// Commands:
//
//	bp validate <file...> [--json]   schema + semantic checks (exit 1 on errors)
//	bp show <file> [--json]          summary or raw JSON
//	bp diff <a> <b>                  phase-by-phase differences
//	bp convert <file> --to ms|s      scale time fields (--out writes file)
//	bp qr <file> [--png PATH] [--terminal] [--size N]
//	bp new --from <template> [--out PATH] [--dir DIR]
//	bp skill                    print the agent instructions (SKILL.md)
//	bp skill --install --dir DIR  install a stub skill into DIR/brew-profiles (DIR = skills root, required)
//	bp tui                           interactive browser (same as no args)
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/theverything/beanpounder-bp/internal/profile"
	"github.com/theverything/beanpounder-bp/internal/qr"
	"github.com/theverything/beanpounder-bp/internal/render"
	"github.com/theverything/beanpounder-bp/internal/tui"
	"github.com/theverything/beanpounder-bp/internal/validate"
	"github.com/theverything/beanpounder-bp/skill"
	"github.com/theverything/beanpounder-bp/templates"
)

const usage = `bp — BeanPounder brew profile tool

Usage:
  bp                     interactive TUI (profiles in --dir, default ./profiles)
  bp validate <f...>     schema + semantic checks; exit 1 on errors
  bp show <f>            summary (--json for raw)
  bp diff <a> <b>        differences between two profiles
  bp convert <f> --to ms|s [--out PATH]
  bp qr <f> [--png PATH] [--terminal] [--size N] [--payload-only]
  bp new --from NAME [--out PATH] [--dir DIR]
  bp skill              print the agent instructions (SKILL.md)
  bp skill --install --dir DIR
                        install a stub skill into DIR/brew-profiles
                        (DIR = the harness skills root, required)
  bp templates           list embedded templates

Flags:
  --dir DIR   profiles directory (TUI + new), default ./profiles
`

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		dir := flag.String("dir", "./profiles", "profiles directory")
		flag.CommandLine.Parse(args)
		if err := tui.Run(*dir); err != nil {
			fmt.Fprintln(os.Stderr, "tui:", err)
			os.Exit(1)
		}
		return
	}

	cmd, rest := args[0], args[1:]
	var code int
	var err error
	switch cmd {
	case "validate":
		code, err = cmdValidate(rest)
	case "show":
		code, err = cmdShow(rest)
	case "diff":
		code, err = cmdDiff(rest)
	case "convert":
		code, err = cmdConvert(rest)
	case "qr":
		code, err = cmdQR(rest)
	case "new":
		code, err = cmdNew(rest)
	case "skill":
		fs := flag.NewFlagSet("skill", flag.ExitOnError)
		install := fs.Bool("install", false, "install a stub skill pointing agents to 'bp skill'")
		dir := fs.String("dir", "", "skills root for --install (required; a brew-profiles/ subdirectory is created inside it)")
		parseFS(fs, map[string]bool{"dir": true}, rest)
		if *install {
			if *dir == "" {
				fmt.Fprintln(os.Stderr, "bp skill --install requires --dir: the harness skills root (e.g. --dir ~/.pi/agent/skills)")
				os.Exit(2)
			}
			exec, _ := os.Executable()
			path, err := skill.InstallStub(*dir, exec)
			if err != nil {
				fmt.Fprintln(os.Stderr, "bp:", err)
				os.Exit(1)
			}
			fmt.Println("installed stub skill:", path)
			fmt.Println("agents will run `bp skill` for the full instructions")
			return
		}
		fmt.Print(string(skill.Content))
		return
	case "templates":
		cmdTemplates()
		return
	case "tui":
		fs := flag.NewFlagSet("tui", flag.ExitOnError)
		dir := fs.String("dir", "./profiles", "profiles directory")
		_ = fs.Parse(rest)
		err = tui.Run(*dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tui:", err)
			code = 1
		}
	case "help", "-h", "--help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintln(os.Stderr, "unknown command:", cmd)
		fmt.Print(usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bp:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

// parseFS parses flags that may appear after positional args. valueFlags lists
// flags that consume the next arg as their value.
func parseFS(fs *flag.FlagSet, valueFlags map[string]bool, args []string) []string {
	var flagArgs, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flagArgs = append(flagArgs, a)
			name := strings.SplitN(strings.TrimLeft(a, "-"), "=", 2)[0]
			if valueFlags[name] && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	_ = fs.Parse(flagArgs)
	return append(positional, fs.Args()...)
}

// loadProfile parses a file and validates it. Returns the profile and result.
func loadProfile(path string) (*profile.Profile, validate.Result, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, validate.Result{}, err
	}
	var p profile.Profile
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, validate.Result{}, fmt.Errorf("%s: %w", path, err)
	}
	result, _ := validate.Validate(raw)
	return &p, result, nil
}

type jsonIssue struct {
	Level   string `json:"level"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

func cmdValidate(args []string) (int, error) {
	fs := flag.NewFlagSet("validate", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "JSON output")
	files := parseFS(fs, nil, args)
	if len(files) == 0 {
		return 2, fmt.Errorf("validate: need at least one file")
	}

	exit := 0
	type fileReport struct {
		File   string      `json:"file"`
		Valid  bool        `json:"valid"`
		Issues []jsonIssue `json:"issues"`
	}
	var reports []fileReport

	for _, f := range files {
		_, result, err := loadProfile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", f, err)
			exit = 1
			continue
		}
		if !*asJSON {
			fmt.Printf("%s: ", f)
			if !result.HasErrors() && len(result.Warnings()) == 0 {
				fmt.Println("valid")
			} else {
				fmt.Printf("%d error(s), %d warning(s)\n", len(result.Errors()), len(result.Warnings()))
				for _, iss := range result.Issues {
					fmt.Printf("  [%s] %s: %s\n", iss.Level, iss.Field, iss.Message)
				}
			}
		}
		rep := fileReport{File: f, Valid: !result.HasErrors()}
		for _, iss := range result.Issues {
			rep.Issues = append(rep.Issues, jsonIssue{iss.Level, iss.Field, iss.Message})
		}
		reports = append(reports, rep)
		if result.HasErrors() {
			exit = 1
		}
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if len(reports) == 1 {
			_ = enc.Encode(reports[0])
		} else {
			_ = enc.Encode(reports)
		}
	}
	return exit, nil
}

func cmdShow(args []string) (int, error) {
	fs := flag.NewFlagSet("show", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "raw JSON output")
	files := parseFS(fs, nil, args)
	if len(files) != 1 {
		return 2, fmt.Errorf("show: need exactly one file")
	}
	p, _, err := loadProfile(files[0])
	if err != nil {
		return 1, err
	}
	if *asJSON {
		out, err := p.MarshalPretty()
		if err != nil {
			return 1, err
		}
		fmt.Println(string(out))
		return 0, nil
	}
	fmt.Print(render.Summary(p))
	fmt.Println(render.Curve(p, 90, 14))
	return 0, nil
}

func cmdDiff(args []string) (int, error) {
	fs := flag.NewFlagSet("diff", flag.ExitOnError)
	files := parseFS(fs, nil, args)
	if len(files) != 2 {
		return 2, fmt.Errorf("diff: need exactly two files")
	}
	a, _, err := loadProfile(files[0])
	if err != nil {
		return 1, err
	}
	b, _, err := loadProfile(files[1])
	if err != nil {
		return 1, err
	}
	for _, l := range render.Diff(a, b) {
		fmt.Println(l)
	}
	return 0, nil
}

func cmdConvert(args []string) (int, error) {
	fs := flag.NewFlagSet("convert", flag.ExitOnError)
	to := fs.String("to", "s", "target time unit: ms or s")
	out := fs.String("out", "", "write to file (default stdout)")
	files := parseFS(fs, map[string]bool{"to": true, "out": true}, args)
	if len(files) != 1 {
		return 2, fmt.Errorf("convert: need exactly one file")
	}
	p, _, err := loadProfile(files[0])
	if err != nil {
		return 1, err
	}
	switch *to {
	case "s":
		p.ConvertTime(0.001)
	case "ms":
		p.ConvertTime(1000)
	default:
		return 2, fmt.Errorf("convert: --to must be ms or s")
	}
	data, err := p.MarshalPretty()
	if err != nil {
		return 1, err
	}
	if *out != "" {
		return 0, os.WriteFile(*out, data, 0o644)
	}
	fmt.Println(string(data))
	return 0, nil
}

func cmdQR(args []string) (int, error) {
	fs := flag.NewFlagSet("qr", flag.ExitOnError)
	pngPath := fs.String("png", "", "write PNG to this path")
	terminal := fs.Bool("terminal", false, "render QR in the terminal")
	size := fs.Int("size", 512, "PNG size in pixels")
	payloadOnly := fs.Bool("payload-only", false, "print only the payload")
	files := parseFS(fs, map[string]bool{"png": true, "size": true}, args)
	if len(files) != 1 {
		return 2, fmt.Errorf("qr: need exactly one file")
	}
	p, result, err := loadProfile(files[0])
	if err != nil {
		return 1, err
	}
	if result.HasErrors() {
		return 1, fmt.Errorf("profile has errors; fix before sharing")
	}
	raw, err := p.Marshal()
	if err != nil {
		return 1, err
	}
	payload, err := qr.Payload(raw)
	if err != nil {
		return 1, err
	}

	switch {
	case *payloadOnly:
		fmt.Println(payload)
	case *terminal:
		term, err := qr.Terminal(payload, true)
		if err != nil {
			return 1, err
		}
		fmt.Println(term)
	default:
		fmt.Printf("payload: %d chars (limit %d), EC %s\n", len(payload), qr.MaxPayloadChars, qr.LevelName(payload))
	}

	if *pngPath != "" {
		data, err := qr.PNG(payload, *size)
		if err != nil {
			return 1, err
		}
		if err := os.WriteFile(*pngPath, data, 0o644); err != nil {
			return 1, err
		}
		fmt.Fprintln(os.Stderr, "wrote", *pngPath)
	} else if *pngPath == "" && !*payloadOnly && !*terminal {
		// convenience: default PNG next to the profile
		base := strings.TrimSuffix(filepath.Base(files[0]), ".json")
		out := filepath.Join(filepath.Dir(files[0]), base+"-qr.png")
		data, err := qr.PNG(payload, *size)
		if err != nil {
			return 1, err
		}
		if err := os.WriteFile(out, data, 0o644); err != nil {
			return 1, err
		}
		fmt.Fprintln(os.Stderr, "wrote", out, "(use --png to choose a path, --payload-only for text)")
	}
	return 0, nil
}

func cmdNew(args []string) (int, error) {
	fs := flag.NewFlagSet("new", flag.ExitOnError)
	from := fs.String("from", "", "template name")
	out := fs.String("out", "", "output path")
	dir := fs.String("dir", "./profiles", "profiles directory")
	parseFS(fs, map[string]bool{"from": true, "out": true, "dir": true}, args)

	if *from == "" {
		fmt.Println("templates:")
		for _, t := range templates.Names() {
			fmt.Println("  " + t)
		}
		return 0, nil
	}
	data, err := templates.Get(*from)
	if err != nil {
		return 1, err
	}
	target := *out
	if target == "" {
		target = filepath.Join(*dir, *from+".json")
	}
	if _, err := os.Stat(target); err == nil {
		return 1, fmt.Errorf("%s already exists", target)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 1, err
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return 1, err
	}
	fmt.Println("created", target)
	return 0, nil
}

func cmdTemplates() {
	for _, t := range templates.Names() {
		fmt.Println(t)
	}
}
