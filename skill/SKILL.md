---
name: brew-profiles
description: Build, validate, and share BeanPounder espresso brew profiles (ESP32-S3 flow-profiling controller for espresso machines). Use when working with BeanPounder profile JSON, the bp tool, brew profiles, or QR profile transfer.
---

# BeanPounder brew profiles

`bp` is an unofficial CLI/TUI for BeanPounder brew profiles. The controller stores
profiles as JSON (the firmware calls it "Gaggiuino JSON", times in **milliseconds**).
The agent edits the JSON; `bp` validates and renders it; the human imports it into
the Bean Pounder mobile app (QR or JSON import) and pulls shots on the machine.

These instructions are also printable via `bp skill` — use that to load them into any
agent or harness.

Full format reference: `docs/SCHEMA.md` in the bp repo (canonical schema:
`schema/brew-profile.schema.json`, embedded in the binary).

## Tooling

Install with `go install github.com/theverything/beanpounder-bp/cmd/bp@latest`, or build from
source (`go build -o bp ./cmd/bp`). Profiles live in a `profiles/` directory (default
`./profiles`; the TUI and `bp new` take `--dir`).

```bash
bp validate <file...> [--json]   # schema + semantic checks; exit 1 on errors
bp show <file>                   # settings, warnings, curve, phase cards (--json for raw)
bp diff <a> <b>                  # phase-by-phase differences
bp convert <file> --to ms|s      # time-unit conversion
bp qr <file> [--png PATH]        # BPP:1:Z: payload + QR PNG for the app
bp qr <file> --terminal          # show the QR in the terminal (user runs this themselves)
bp new --from <template>         # scaffold starter profiles
bp skill                         # print these instructions (for agents)
bp skill --install --dir DIR   # install a stub into DIR/brew-profiles (DIR = skills root)
bp                               # interactive TUI browser (j/k, enter, v, d, g, n)
```

Tests: `go test ./...`.

## Workflow with the user

1. Discuss the shot (preinfusion, ramp, decline, stops) and edit/create the JSON in `profiles/`.
2. Always run `bp validate` before handing it over — fix every error, review warnings.
3. Run `bp show` and compare the limits at the top with what the user asked for. If one says
   `no limit` or `phases have no cap`, tell the user before handing the profile over.
4. Hand over: `bp qr <file>` (PNG to scan in the app) or the JSON file for the app's
   "Import JSON". The user imports, saves to the controller, and pulls a shot.
5. User reports the result; adjust and repeat. Keep a diff (`bp diff old new`) when iterating.

## Reading `bp show`

- Duration: the longest the shot can run. `no limit (about N s)` means no time stop bounds it,
  and N is a guess. `(global stop N s)` appears when the phases end before that stop.
- Dose out: the scale weight that ends the shot, not a prediction of what ends up in the cup.
  A time stop can end the shot first.
- Peak pressure / Peak flow: the highest target or cap in any phase. `N phases have no cap`
  means those phases can go past it, so it is not a hard maximum.
- Also stops at: any other global stop, such as water pumped.
- Issues: the same errors and warnings as `bp validate`.
- Graph: phase numbers run along the top; phases too narrow to label are skipped. Phases with no
  time stop are drawn at a guessed length.
- Cards: every setting of each phase.

## Schema essentials (verify with bp, don't rely on memory)

- Top level: `name`, `phases` (1–25), `globalStopConditions`, optional `waterTemperature`, optional `profileKey`.
- Phase: `type` PRESSURE|FLOW; `target{start?, end, curve, time, adaptive?}`; `restriction` (0 = none; pressure phase caps flow ml/s, flow phase caps pressure bar); `stopConditions{}`.
- Curves: INSTANT (time 0), LINEAR, EASE_IN, EASE_OUT, EASE_IN_OUT. Times in ms.
- Phase stops (advance when ANY met): time, pressureAbove/Below, flowAbove/Below, waterPumpedInPhase, weight.
- Global stops (end shot): time, weight, waterPumped.
- Device limits: 3967 bytes; QR payload ≤ 3391 chars; `start: -1` = start from measured value (live start).

## Cautions

- Profiles drive the pump and valves of a mains-powered machine. Never hand over a
  profile that hasn't passed `bp validate`, and tell the user to test gradually.
- The agent must NOT try to run shots or touch the machine's serial port (opening it
  can restart the controller; BLE is single-client and competes with the phone app).
- `bp validate` warnings about weight stops mean a paired scale is required.
- Times ≤ 100 ms can be misread by older app versions.
