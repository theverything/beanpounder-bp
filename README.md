# bp — BeanPounder brew profile tool

[![Test](https://github.com/theverything/beanpounder-bp/actions/workflows/test.yml/badge.svg)](https://github.com/theverything/beanpounder-bp/actions/workflows/test.yml)

Unofficial CLI and TUI for [BeanPounder](https://beanpounder.com) espresso brew
profiles: create, validate, diff, and share the JSON profiles that run on the
BeanPounder ESP32-S3 flow-profiling controller.

BeanPounder adds pressure/flow profiling and brew-by-weight to machines like the
Rancilio Silvia Pro X without replacing the factory controller. This tool works with
the profile JSON format the controller and mobile app use (the firmware calls it
"Gaggiuino JSON"; times are in milliseconds).

- Full format reference: [`docs/SCHEMA.md`](docs/SCHEMA.md)
- Machine-readable schema: [`schema/brew-profile.schema.json`](schema/brew-profile.schema.json)
- Agent instructions: `bp skill` (prints them) or `bp skill --install --dir DIR` (installs a stub skill)

## Install

With Go 1.24 or newer:

```bash
go install github.com/theverything/beanpounder-bp/cmd/bp@latest
```

Without Go: releases after v0.0.5 have downloads for Linux, macOS, and Windows on the
[releases page](https://github.com/theverything/beanpounder-bp/releases), with SHA-256
checksums in `checksums.txt`. Unpack the one for your system and put `bp` on your
PATH. The binaries are not signed, so macOS and Windows may warn the first time you
run one.

Or build from source:

```bash
git clone https://github.com/theverything/beanpounder-bp
cd beanpounder-bp
go build -o bp ./cmd/bp
```

## Usage

```
bp                     interactive TUI (profiles in --dir, default ./profiles)
bp validate <f...>     schema + semantic checks; exit 1 on errors
bp show <f>            settings, curve preview, and phase cards (--json for raw)
bp diff <a> <b>        differences between two profiles
bp convert <f> --to ms|s [--out PATH]
bp qr <f> [--png PATH] [--terminal] [--size N] [--payload-only]
bp new --from NAME [--out PATH] [--dir DIR]
bp skill               print the agent instructions (SKILL.md)
bp skill --install --dir DIR
                       install a stub skill into DIR/brew-profiles
                       (DIR = the harness skills root, required)
bp templates           list embedded templates
bp version             print the version (also --version)
```

### Reading a profile

`bp show` and the TUI's profile view print the same page (in color in a terminal):

```
Flow preinfusion — 2 phases · 323 bytes
Duration       up to 33 s (global stop 45 s)
Dose out       no limit
Peak pressure  9 bar
Peak flow      6 ml/s

1                     2
······················┊·····································································
····························································································
······················┊·····································································
┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄············●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●●
······················┊··········●●●························································
······················┄·┄·┄·┄·┄●●●┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·┄·
······················┊·······●●····························································
····························●●●·····························································
······················┊···●●●·······························································
························●●●·································································
···········●●●●●●●●●●●●●●···································································
······●●●●●●················································································
·●●●●●●···············┊·····································································
●●··························································································
0s … 33.0s  legend: ● pressure (0–12 bar)  ● flow (0–10 ml/s)  ┄ cap

╭─ 1 FLOW ───────────────────╮ ╭─ 2 PRESSURE ───────────────╮
│ 0 → 2 ml/s                 │ │ 2 → 9 bar                  │
│ Curve linear, 5 s          │ │ Curve linear, 5 s          │
│ Cap   press ≤9 bar         │ │ Cap   flow ≤6 ml/s         │
│ Stop  time 8 s             │ │ Stop  time 25 s            │
╰────────────────────────────╯ ╰────────────────────────────╯
```

- **Limits:** the longest the shot can run, the weight that ends it, and the highest
  pressure and flow any phase asks for or allows. Phases with no cap are counted,
  since they can go past the peak shown. Water temperature is listed when it is set.
- **Issues:** errors and warnings from `bp validate`, when there are any.
- **Graph:** pressure and flow over time, with phase numbers along the top. Phases too
  narrow to label are skipped. A phase with a time stop is drawn at its longest, so
  it takes less time than shown if weight or pressure ends it early. The length of a
  phase with no time stop is a guess.
- **Cards:** every setting of each phase. A phase ends when any of its stops is met.

### TUI keys

| Key | Action |
|---|---|
| `↑`/`↓` or `k`/`j` | move, or scroll inside a profile (also PgUp/PgDn) |
| `enter` | open the selected profile |
| `v` | validate all profiles |
| `d` | diff two profiles |
| `g` | show the QR code (`p` saves a PNG) |
| `n` | create a profile from a template |
| `r` | reload the profiles directory |
| `?` | help |
| `q` or `esc` | back, or quit from the list |

### Validation

`bp validate` checks the JSON schema **and** semantic rules the schema can't express
(target and restriction limits, adaptive-phase constraints, the 3967-byte device limit,
weight-stop requirements), and warns about unknown fields, phases that may never
advance, shots with no time or water backstop, and ramps cut short.

## Sharing profiles via QR

`bp qr <profile>` writes a PNG; add `--terminal` to show the code in the terminal
instead, ready to scan off the screen. It reproduces BeanPounder's "BPP v1" QR format:
`BPP:1:Z:` + Base45(zlib(JSON)). Scan the PNG in the Bean Pounder app
(profile → Scan QR); the app imports it and saves to your controller over BLE.
See [`docs/SCHEMA.md`](docs/SCHEMA.md) for the format details.

## Templates

`bp new --from <name>` scaffolds from embedded examples:

- `gentle-rise` — the official sample published by BeanPounder
- `simple-9bar` — basic pressure profile (community starter)
- `flow-preinfusion` — flow preinfusion into a pressure ramp (community starter)

## Development

```bash
gofmt -l .
go vet ./...
go test ./...
```

GitHub Actions runs the same checks on pull requests and pushes to `main`. Pushing a
`v*` tag builds the release downloads and publishes them as a GitHub release.

## Disclaimer

This is an unofficial, community project. It is **not affiliated with, endorsed by,
or supported by BeanPounder**; "Bean Pounder" and related names are trademarks of
their respective owners. The profile format was reverse-engineered from publicly
available BeanPounder materials for interoperability and may change in future
firmware releases without notice.

Profiles drive the pump and valves of a mains-powered espresso machine. Validate
profiles with `bp validate`, test gradually, and use at your own risk. There is no
warranty; see the MIT LICENSE.
