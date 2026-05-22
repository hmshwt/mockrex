# Phase 2 Plan: Struct Detector & Builder Generator

## What Has Been Built So Far
- CLI loads packages, finds interfaces, prints methods and structs (see Phase 1).

## Where to Find Previous Code
- `/cmd/mockrex/` (CLI)
- `/internal/mockrex/loader.go`, `/internal/mockrex/analyze.go` (interface/struct detection)
- `/examples/mockapp/` (sample interfaces)

## What You Need to Implement
- `internal/mockrex/templates/builders.tmpl`: Template for builder code.
- `internal/mockrex/writer.go`: Emits `test/builders/gen_builders.go`.
- `test/builders/` in `/examples/mockapp/`.
- For each detected struct, generate a builder with:
  - `XxxBuilder` struct
  - `NewXxxBuilder()`
  - `WithXxx()` setters
  - `Build()`
  - `FromMap()`
  - `ResolveXxx()`

## What to Test
- Generated builders compile and work as expected.
- `FromMap` handles all supported types.
- Output is idempotent.
- See spec-v5.md, Phase 2 for test scenarios.

---

When done, hand off to Phase 3 engineer.