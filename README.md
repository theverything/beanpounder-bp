# bp — BeanPounder brew profile tool

Unofficial CLI and TUI for [BeanPounder](https://beanpounder.com) espresso brew
profiles: create, validate, diff, and share the JSON profiles that run on the
BeanPounder ESP32-S3 flow-profiling controller.

BeanPounder adds pressure/flow profiling and brew-by-weight to machines like the
Rancilio Silvia Pro X without replacing the factory controller. This tool works with
the profile JSON format the controller and mobile app use (the firmware calls it
"Gaggiuino JSON"; times are in milliseconds).

- Full format reference: [`docs/SCHEMA.md`](docs/SCHEMA.md)
- Machine-readable schema: [`schema/brew-profile.schema.json`](schema/brew-profile.schema.json)
- Agent instructions: `bp skill` (prints them) or `bp skill --install` (installs a stub skill)

## Install

```bash
go install github.com/theverything/beanpounder-bp/cmd/bp@latest
```

Or build from source:

```bash
git clone https://github.com/theverything/beanpounder-bp
cd beanpounder-bp
go build -o bp ./cmd/bp
```

Requires Go 1.24+.

## Usage

```
bp                     interactive TUI (profiles in --dir, default ./profiles)
bp validate <f...>     schema + semantic checks; exit 1 on errors
bp show <f>            summary + curve preview (--cards for phase cards, --json for raw)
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

The TUI: `j`/`k` move, `enter` opens a profile (summary + ANSI curve preview;
`c` switches to a card per phase and back, `↑`/`↓` scroll),
`v` validates all, `d` diffs two profiles, `g` shows the QR code (`p` saves a PNG),
`n` creates from a template, `?` help, `q` quit.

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
go test ./...
```

## Disclaimer

This is an unofficial, community project. It is **not affiliated with, endorsed by,
or supported by BeanPounder**; "Bean Pounder" and related names are trademarks of
their respective owners. The profile format was reverse-engineered from publicly
available BeanPounder materials for interoperability and may change in future
firmware releases without notice.

Profiles drive the pump and valves of a mains-powered espresso machine. Validate
profiles with `bp validate`, test gradually, and use at your own risk. There is no
warranty; see the MIT LICENSE.