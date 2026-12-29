// bp — BeanPounder brew profile tool.
//
// With no arguments it opens an interactive TUI browser. With a subcommand it
// runs non-interactively so agents and scripts can drive it.
//
// Commands:
//
//	bp validate <file...> [--json]   schema + semantic checks (exit 1 on errors)
//	bp show <file> [--json]          settings, curve, and phase cards, or raw JSON
//	bp diff <a> <b>                  phase-by-phase differences
//	bp convert <file> --to ms|s      scale time fields (--out writes file)
//	bp qr <file> [--png PATH] [--terminal] [--size N]
//	bp new --from <template> [--out PATH] [--dir DIR]
//	bp skill                    print the agent instructions (SKILL.md)
//	bp skill --install --dir DIR  install a stub skill into DIR/brew-profiles (DIR = skills root, required)
//	bp tui                           interactive browser (same as no args)
//	bp version                       print the version (also --version)
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/theverything/beanpounder-bp/internal/render"
	"github.com/theverything/beanpounder-bp/internal/termqr"
	"github.com/theverything/beanpounder-bp/internal/tui"
	"github.com/theverything/beanpounder-bp/profile"
	"github.com/theverything/beanpounder-bp/qr"
	"github.com/theverything/beanpounder-bp/skill"
	"github.com/theverything/beanpounder-bp/templates"
	"github.com/theverything/beanpounder-bp/validate"
)

const usage = `bp — BeanPounder brew profile tool

Usage:
  bp                     interactive TUI (profiles in --dir, default ./profiles)
  bp validate <f...>     schema + semantic checks; exit 1 on errors
  bp show <f>            settings, curve, and phase cards (--json for raw)
  bp diff <a> <b>        differences between two profiles
  bp convert <f> --to ms|s [--out PATH]
  bp qr <f> [--png PATH] [--terminal] [--size N] [--payload-only]
  bp new --from NAME [--out PATH] [--dir DIR]
  bp skill              print the agent instructions (SKILL.md)
  bp skill --install --dir DIR
                        install a stub skill into DIR/brew-profiles
                        (DIR = the harness skills root, required)
  bp templates           list embedded templates
  bp version             print the version (also --version)

Flags:
  --dir DIR   profiles directory (TUI + new), default ./profiles
`

func main() {
	os.Exit(run(os.Args[1:]))
}

// splitCommand separates the subcommand from its arguments. No arguments, or
// leading flags such as `bp --dir X`, mean the TUI.
func splitCommand(args []string) (string, []string) {
	if len(args) == 0 {
		return "tui", nil
	}
	switch a := args[0]; a {
	case "-h", "-help", "--help":
		return "help", args[1:]
	case "-version", "--version":
		return "version", args[1:]
	default:
		if strings.HasPrefix(a, "-") {
			return "tui", args
		}
		return a, args[1:]
	}
}

// run executes one command and returns the exit code: 0 ok, 1 failure, 2 usage.
func run(args []string) int {
	cmd, rest := splitCommand(args)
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
		code, err = cmdSkill(rest)
	case "templates":
		cmdTemplates()
	case "tui":
		fs := flag.NewFlagSet("tui", flag.ExitOnError)
		dir := fs.String("dir", "./profiles", "profiles directory")
		_ = fs.Parse(rest)
		err = tui.Run(*dir)
	case "help":
		fmt.Print(usage)
	case "version":
		fmt.Println("bp", version())
	default:
		fmt.Fprintln(os.Stderr, "unknown command:", profile.Printable(cmd))
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bp:", profile.Printable(err.Error()))
		if code == 0 {
			code = 1
		}
	}
	return code
}

// version reports the module version Go records at build time: the tag for
// `go install ...@v1.2.3` or a build of a tagged commit, a pseudo-version with
// the commit for other git builds, and "(devel)" when neither is known.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(devel)"
	}
	return info.Main.Version
}

func cmdSkill(args []string) (int, error) {
	fs := flag.NewFlagSet("skill", flag.ExitOnError)
	install := fs.Bool("install", false, "install a stub skill pointing agents to 'bp skill'")
	dir := fs.String("dir", "", "skills root for --install (required; a brew-profiles/ subdirectory is created inside it)")
	parseFS(fs, map[string]bool{"dir": true}, args)
	if !*install {
		fmt.Print(string(skill.Content))
		return 0, nil
	}
	if *dir == "" {
		return 2, fmt.Errorf("skill --install requires --dir: the harness skills root (e.g. --dir ~/.pi/agent/skills)")
	}
	exec, _ := os.Executable()
	path, err := skill.InstallStub(*dir, exec)
	if err != nil {
		return 1, err
	}
	fmt.Println("installed stub skill:", profile.Printable(path))
	fmt.Println("agents will run `bp skill` for the full instructions")
	return 0, nil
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
	p, err := profile.Parse(raw)
	if err != nil {
		return nil, validate.Result{}, fmt.Errorf("%s: %w", path, err)
	}
	result, err := validate.Validate(raw)
	if err != nil {
		return nil, validate.Result{}, fmt.Errorf("%s: %w", path, err)
	}
	return p, result, nil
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
			exit = 1
			if *asJSON {
				reports = append(reports, fileReport{File: f, Issues: []jsonIssue{{"error", "$", err.Error()}}})
			} else {
				fmt.Fprintln(os.Stderr, "bp:", profile.Printable(err.Error()))
			}
			continue
		}
		if !*asJSON {
			fmt.Printf("%s: ", profile.Printable(f))
			if !result.HasErrors() && len(result.Warnings()) == 0 {
				fmt.Println("valid")
			} else {
				fmt.Printf("%d error(s), %d warning(s)\n", len(result.Errors()), len(result.Warnings()))
				for _, iss := range result.Issues {
					fmt.Printf("  [%s] %s: %s\n", iss.Level, iss.Field, iss.Message)
				}
			}
		}
		rep := fileReport{File: f, Valid: !result.HasErrors(), Issues: []jsonIssue{}}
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
	p, result, err := loadProfile(files[0])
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
	width := 92 // three columns of cards when not in a terminal
	if w, _, err := term.GetSize(os.Stdout.Fd()); err == nil && w > 0 {
		width = w
	}
	fmt.Print(render.Heading(p))
	if len(result.Issues) > 0 {
		fmt.Println("\n\x1b[1mIssues\x1b[0m")
	}
	for _, iss := range result.Issues {
		fmt.Printf("  [%s] %s: %s\n", iss.Level, iss.Field, iss.Message)
	}
	fmt.Println()
	fmt.Println(render.Curve(p, min(width, 100), 14))
	fmt.Println()
	fmt.Print(render.Cards(p, width))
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
	for _, l := range profile.Diff(a, b) {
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
		p.ToSeconds()
	case "ms":
		p.ToMillis()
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
	terminal := fs.Bool("terminal", false, "show the QR code in the terminal instead of writing a PNG")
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
	for _, iss := range result.Warnings() {
		fmt.Fprintf(os.Stderr, "[warn] %s: %s\n", iss.Field, iss.Message)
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
		code, err := termqr.Terminal(payload)
		if err != nil {
			return 1, err
		}
		if w, h, err := term.GetSize(os.Stdout.Fd()); err == nil {
			cols, lines := termqr.TerminalSize(code)
			if w < cols {
				return 1, fmt.Errorf("qr: the code needs %d columns and this terminal has %d; widen it, zoom out, or use --png", cols, w)
			}
			if h < lines {
				fmt.Fprintf(os.Stderr, "[warn] the code needs %d lines and this terminal has %d; zoom out to see all of it\n", lines, h)
			}
		}
		fmt.Println(code)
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
		fmt.Fprintln(os.Stderr, "wrote", profile.Printable(*pngPath))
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
		fmt.Fprintln(os.Stderr, "wrote", profile.Printable(out), "(use --png to choose a path, --payload-only for text)")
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
	fmt.Println("created", profile.Printable(target))
	return 0, nil
}

func cmdTemplates() {
	for _, t := range templates.Names() {
		fmt.Println(t)
	}
}
