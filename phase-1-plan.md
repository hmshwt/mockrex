# Phase 1 Plan: CLI Shell & Interface Loader

## What Has Been Built So Far
- The project structure is defined (see common brief).
- No code generation yet; this is the foundation phase.

## Where to Find Previous Code
- See `/cmd/mockrex/` for the CLI entrypoint (to be created).
- See `/internal/mockrex/` for generator logic (to be created).
- Example interfaces: `/examples/mockapp/`.

## What You Need to Implement
- `cmd/mockrex/main.go`: CLI with flag parsing (`-packages`, `-dry-run`).
- `internal/mockrex/config.go`: Flag/config structs.
- `internal/mockrex/loader.go`: Loads Go packages using `golang.org/x/tools/go/packages`.
- `internal/mockrex/analyze.go`: Walks loaded packages, finds interfaces, extracts method signatures.
- Minimal Go module for testing: `/examples/mockapp/`.

## What to Test
- Run with `-dry-run` and verify it prints found interfaces and structs used in port methods.
- Example output:
  - Found interface: ...
  - Methods: ...
  - Found struct: ...
- See spec-v5.md, Phase 1 for test scenarios.

---

When done, hand off to Phase 2 engineer.