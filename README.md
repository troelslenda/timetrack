# timetrack

A simple Go CLI for start/stop time tracking in a readable JSON file.

## Features

- Running `timetrack` toggles between start and stop:
  - If no active timer exists, a timer starts.
  - If an active timer exists, that timer stops.
- Start note is optional.
- Stop note is required.
- If a start note was set, it is prefilled on stop for quick edits.
- Optional `fzf` resume helper that lists timers from the last 48 hours.
- `--summary` shows day span as: first start to last end.
- Projects are selected from a predefined list (via `fzf` when available, otherwise numeric/manual input):
  - medarbejder udvikling
  - support
  - drift
  - tekniske problemer
  - kursus
  - etc
- Project selection is available on both start and stop.
- Stores data in `~/.timetrack/timers.json` by default (override with `--file`).

## Install

```bash
go build -o timetrack .
```

## Usage

```bash
# Start or stop timer
timetrack

# Optional project label (for future Promark mapping)
timetrack --project "Project A"

# Day-length spans
timetrack --summary

# Use a custom file
timetrack --file ./timers.json
```

## File format

```json
{
  "entries": [
    {
      "id": "20260402T120000.000000000",
      "project": "Project A",
      "note": "Investigating API latency",
      "start": "2026-04-02T12:00:00Z",
      "end": "2026-04-02T13:05:00Z"
    }
  ]
}
```

This is intentionally editable by hand.
