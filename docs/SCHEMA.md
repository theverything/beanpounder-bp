# BeanPounder brew profile JSON schema

The JSON the BeanPounder controller stores and runs — the firmware banner calls it
"Gaggiuino JSON". Reverse-engineered 2026-12-24 from beanpounder.com's public website
bundle and firmware release; times are in **milliseconds**.

Machine-readable version: [`schema/brew-profile.schema.json`](schema/brew-profile.schema.json)
(draft 2020-12; embedded in the `bp` binary). Validate any profile with `bp validate`.

Official example: [`templates/gentle-rise.json`](templates/gentle-rise.json), also
published at https://beanpounder.com/images/app-guide/gentle-rise.json.

## Top level

```json
{
  "name": "My profile",
  "phases": [ ... ],
  "globalStopConditions": { ... },
  "waterTemperature": 93
}
```

| Field | Type | Notes |
|---|---|---|
| `name` | string | Label used by the app |
| `phases` | array | 1–25 items ("no phases" / "too many phases" are firmware errors) |
| `globalStopConditions` | object | Shot-level stops; `{}` is valid |
| `waterTemperature` | number (°C) | Optional |
| `profileKey` | string | Optional; appears in web-editor exports; purpose unconfirmed (likely an app sync id) |

## Phase (step)

```json
{
  "type": "PRESSURE",
  "target": { "start": 3, "end": 9, "curve": "LINEAR", "time": 4000 },
  "restriction": 6,
  "stopConditions": { "time": 10000 }
}
```

| Field | Type | Notes |
|---|---|---|
| `type` | `"PRESSURE"` \| `"FLOW"` | "invalid phase.type (expected FLOW/PRESSURE)" is a firmware error |
| `target.start` | number | bar (PRESSURE) or ml/s (FLOW). Optional. `-1` = start from the measured value ("Live start") — inferred from the firmware's built-in default profile |
| `target.end` | number | bar or ml/s — the value the ramp reaches |
| `target.curve` | `"INSTANT"` \| `"LINEAR"` \| `"EASE_IN"` \| `"EASE_OUT"` \| `"EASE_IN_OUT"` | INSTANT applies `end` immediately (use `time: 0`) |
| `target.time` | integer, **milliseconds** | Ramp duration. Device/Gaggiuino JSON is ms; the web editor's import asks whether a file is ms (device) or s |
| `target.adaptive` | boolean, optional | FLOW steps only; "adaptive requires a preceding phase and an instant FLOW hold" (firmware). Holds the smoothed pump flow captured at the step transition until the step ends (UI: "Adaptive", available from step 2) |
| `restriction` | number | `0` = no restriction. In a PRESSURE phase it caps **flow** (ml/s, UI max 10); in a FLOW phase it caps **pressure** (bar, UI max 9) |
| `stopConditions` | object | All keys optional; the phase advances when **any** condition is met (OR) |

### Phase stopConditions

| Key | Unit | Meaning |
|---|---|---|
| `time` | ms | Elapsed time within this phase |
| `pressureAbove` / `pressureBelow` | bar | Measured pressure crosses threshold |
| `flowAbove` / `flowBelow` | ml/s | Measured flow crosses threshold |
| `waterPumpedInPhase` | g | Water pumped during this phase (estimated pump model; resets each step) |
| `weight` | g | Total shot weight on the scale, **including earlier steps** (needs a paired scale) |

## globalStopConditions

Ends the whole shot when any condition is met:

| Key | Unit | Meaning |
|---|---|---|
| `time` | ms | Total shot time |
| `weight` | g | Total shot weight (scale) |
| `waterPumped` | g | Total water pumped this shot (estimated) |

(`pressureAbove/Below` and `flowAbove/Below` exist in firmware strings but the web UI
only offers time/weight/water pumped globally.)

## Device limits

- Profile size: **3967 bytes** (the device rejects with `PROFILE_TOO_LONG`; the web
  editor flags anything larger).
- QR payload: **≤ 3391 chars** for a single QR code.
- Firmware error codes: `INVALID_PROFILE_JSON`, `PROFILE_TOO_LONG`, `INVALID_INDEX`,
  `REVISION_CONFLICT`.
- Times ≤ 100 ms can be misread by older mobile app versions.

## How profiles reach the device

- Stored in NVS **slots** with revisions; the serial `GO` command runs the active slot.
- Transfer is BLE: `PROFILES_LIST`, `WRITE_PROFILE`, `SET_ACTIVE_SLOT`,
  `DELETE_PROFILE`, `PROFILE_READ`, chunked/zlib `PROFILE_BULK_*`, plus QR export for
  phone import. Only one BLE client at a time.
- The web profile editor (beanpounder.com/profile-editor) exports this exact JSON;
  the mobile app imports it via "Import JSON" or "Scan QR".

## Sharing via QR code ("Format BPP v1")

Profiles move phone-to-phone (or phone-to-app) as a single QR code. The device never
sees the QR — the mobile app scans it, then sends the profile over BLE.

Payload pipeline:

1. Serialize + validate the profile to JSON.
2. Compress: **zlib stream, deflate level 9**.
3. Encode: **Base45** (RFC 9285 alphabet `0-9A-Z $%*+-./:`, 2 bytes → 3 chars).
4. Prefix the literal string **`BPP:1:Z:`** (BeanPounder Profile, v1, zlib).
5. Cap: whole payload **≤ 3391 chars**.

QR rendering (as done by the web editor): single segment, alphanumeric mode; error
correction **H** if payload ≤ 1852 chars, otherwise **M**; version auto-chosen;
margin 4.

`bp qr` reproduces this format (payload + PNG + terminal render). Verified by
round-tripping the official gentle-rise example: 449 B JSON → 213 B zlib →
~328-char payload → QR version 16 (EC H), decoding back to identical JSON.

Scan side: mobile app → open profile → "Scan QR" → choose image (camera roll works
too). The app decodes, imports into its profile editor, then saves to the controller
over BLE.

## Caveats / unknowns

- `start: -1` = "measured start" is inferred from the firmware's built-in default,
  not documented.
- Whether the firmware rejects unknown top-level keys: untested.
- `profileKey` purpose unconfirmed.
- Schema derived from firmware `2026-12-07a-scale-freshness` (site release as of
  2026-12-24). The format is the "Gaggiuino JSON" family and may evolve; re-verify
  if behavior differs.

## Sources (all public)

- https://beanpounder.com/profile-editor — web bundle (UI labels, import/export
  logic, 25-step cap, 3967 B flag, ms-vs-s import option, QR payload format)
- https://beanpounder.com/images/app-guide/gentle-rise.json — official example
- https://beanpounder.com/flash/production/manifest.json — firmware release manifest
- Firmware validation strings and embedded defaults, from the publicly downloadable
  `firmware-app.bin` for each release

## How to re-check after a firmware release

- `curl -s https://beanpounder.com/flash/production/manifest.json` gives the current
  release; the manifest lists `firmware-app.bin`, whose strings include the profile
  validation messages (`strings firmware-app.bin | grep '\[profile\]'`).
- The web bundle hash changes with releases; re-fetch /profile-editor and grep for
  `EASE_IN_OUT` / `stopConditions`.