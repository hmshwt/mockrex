# Specrex — Design Document v2

## Overview

Specrex is a deterministic, scenario-based test execution engine for Go. It operates as a **CLI-first tool** that drives code generation, skeleton scaffolding, and test execution over a typed intermediate representation derived from Go's type system.

It is not a mocking library. It is a **scenario interpreter** over a dependency graph — where scenarios are compiled YAML, mocks are provided by a pluggable backend, and execution is deterministic by construction.

---

## Core Principles

**Single source of truth.** All type information flows exclusively from `go/types` and `go/packages`. No type definitions are duplicated downstream.

**Strict scenario isolation.** Each scenario run creates a fully isolated `ScenarioInstance`, `StateStore`, and `MockPlan`. No shared mutable state exists across scenarios.

**Determinism by construction.** Given the same IR, fixtures, and state transitions, Specrex always produces identical results — enforced structurally, not by convention.

**Pluggable mock backend.** Specrex defines a `MockBackend` interface internally. v1 ships a testify/mockery backend. Future versions may ship a native backend. User code never touches the backend directly.

**Export boundary.** Specrex operates only on exported interfaces, types, and constructible return values.

---

## Architecture

```
CLI Command
    │
    ├── specrex generate   →  Type Kernel  →  Backend.Generate()  →  Generated Structs
    │
    ├── specrex scaffold   →  Type Kernel  →  Skeleton Writer  →  YAML stubs
    │
    └── specrex run        →  Scenario Compiler
                                    │
                               Scenario IR
                                    │
                             Execution Engine
                            /        |        \
                    Resolver    StateStore    MockBackend
                                    │
                               Materializer
                                    │
                           Go Usecase Execution
```

---

## The MockBackend Abstraction

This is the central architectural decision in v2. The engine never calls testify or mockery directly. It speaks to a `MockBackend` interface:

```
MockBackend
  Generate(iface InterfaceType) → error        // codegen step
  Setup(plan MockPlan) → BoundMock             // before each scenario
  Assert(bound BoundMock) → []Violation        // after each scenario
```

`BoundMock` is an opaque handle — the engine passes it to the usecase constructor and the backend owns its internals entirely.

### v1: Testify/Mockery Backend

- `Generate` delegates to mockery, invoking it programmatically or via shell
- `Setup` translates `MockPlan` rules into `mock.On(...).Return(...)` chains
- `Assert` calls `mock.AssertExpectations`
- Type mismatches in `On/Return` (runtime risk in raw testify) are caught earlier by the Scenario Compiler validating against the Type Kernel before `Setup` is ever called

### v2+: Native Backend (optional, future)

- `Generate` emits Specrex-native mock structs
- Full compile-time type safety end to end
- No testify dependency in user test graph
- Only built if adoption justifies the investment

### What this buys you now

- The engine, IR, Resolver, and StateStore are written once and never change when backends change
- You can ship v1 with an honest "built on testify/mockery" story
- You can benchmark or A/B test backends without touching engine code
- Users with existing mockery mocks can potentially plug them in directly

---

## Type Safety Across the Stack

| Layer | Safety level | Mechanism |
|---|---|---|
| Mock struct implements interface | Compile time | Go type system (mockery guarantee) |
| `On/Return` argument types (testify backend) | Scenario compile time | Type Kernel validates YAML fixtures before Setup |
| `On/Return` argument types (native backend) | Go compile time | Generated typed setters |
| Fixture field types | Scenario compile time | Fixture Compiler validates against Type Kernel |
| Usecase input types | Scenario compile time | Scenario Compiler validates against Type Kernel |

The Type Kernel's scenario-compile-time validation closes the runtime gap that raw testify/mockery leaves open. This is a meaningful safety improvement over using mockery directly.

---

## Component Responsibilities

### Type Kernel
- Built from `go/types` + `go/packages`
- Produces a normalized, immutable IR schema: `StructType`, `InterfaceType`, `MethodSignature`
- Read-only after construction; never mutated at runtime
- Consumed by: Scenario Compiler, Fixture Compiler, Skeleton Writer, MockBackend.Generate

### MockBackend (interface)
- Owned by `internal/mockbackend`
- Concrete implementations live in `internal/mockbackend/testify/` and future `internal/mockbackend/native/`
- Selected at CLI invocation time; defaults to testify backend in v1
- The engine depends only on the interface, never on a concrete backend

### Scenario Compiler
- Parses YAML scenario files
- Validates against the Type Kernel (method names, argument types, return types)
- Produces a fully validated `ScenarioIR`
- Catches type mismatches that testify would only surface at runtime

### Scenario IR
- Executable graph: `UsecaseRef`, `Inputs`, `Fixtures`, `Mocks`, `ExecutionPlan`, `Assertions`
- Immutable after compilation
- Backend-agnostic: no testify types appear here

### Skeleton Writer
- Triggered by `specrex scaffold`
- Emits a YAML stub for a scenario and its fixtures if they do not already exist
- Stubs are valid but unfilled — the user provides the semantic detail

### Execution Engine
- Runs a `ScenarioIR` as a reactive interpreter
- Calls `MockBackend.Setup(plan)` before usecase execution to obtain `BoundMock` handles
- Injects `BoundMock` instances into the usecase via constructor or option pattern
- Calls `MockBackend.Assert(bound)` after execution

### Resolver
- Selects the correct mock rule per invocation using: predicate matching → specificity scoring → priority overrides → deterministic tie-breaking
- Guarantees exactly one rule selected per invocation
- Operates on IR-level rules; translates to backend Setup instructions before execution starts

### Materializer
- The only component allowed to construct Go struct instances
- Executes Construction Plans produced by the Fixture Compiler
- No cross-scenario caching; no shared mutable instances

### StateStore
- Isolated per `ScenarioInstance`
- Tracks: call history, call counters, scenario-scoped variables
- Mutated only by the Execution Engine

### Fixture Compiler
- Parses YAML fixture definitions
- Validates field types against the Type Kernel
- Produces typed Construction Plans consumed by the Materializer

---

## Directory Structure

```
specrex/
├── cmd/
│   └── specrex/
│       └── main.go                        # CLI entrypoint
│
├── internal/
│   ├── typekernel/
│   │   ├── kernel.go                      # Build from go/packages + go/types
│   │   ├── schema.go                      # StructType, InterfaceType, MethodSignature
│   │   └── loader.go                      # Package graph loading
│   │
│   ├── ir/
│   │   ├── scenario.go                    # ScenarioIR
│   │   ├── fixture.go                     # ConstructionPlan
│   │   └── mock.go                        # MockPlan, RuleSet — backend-agnostic
│   │
│   ├── mockbackend/
│   │   ├── backend.go                     # MockBackend interface + BoundMock type
│   │   ├── testify/
│   │   │   ├── backend.go                 # Testify/mockery implementation
│   │   │   └── generator.go              # Delegates to mockery for codegen
│   │   └── native/                        # Placeholder — v2 native backend
│   │       └── .gitkeep
│   │
│   ├── codegen/
│   │   └── runner.go                      # Invokes MockBackend.Generate for a package pattern
│   │
│   ├── scaffold/
│   │   ├── scaffolder.go
│   │   └── templates/
│   │       ├── scenario.yaml.tmpl
│   │       └── fixture.yaml.tmpl
│   │
│   ├── compiler/
│   │   ├── scenario_compiler.go           # YAML → ScenarioIR
│   │   ├── fixture_compiler.go            # YAML → ConstructionPlan
│   │   └── validator.go                   # Type Kernel validation (closes testify runtime gap)
│   │
│   ├── engine/
│   │   ├── engine.go                      # Execution loop
│   │   ├── instance.go                    # ScenarioInstance lifecycle
│   │   ├── resolver.go                    # Rule selection
│   │   ├── materializer.go                # Struct construction
│   │   └── statestore.go                  # Isolated per-scenario state
│   │
│   └── runner/
│       ├── runner.go                      # Orchestrates compile → setup → execute → assert
│       ├── gotest.go                      # testing.T bridge
│       └── report.go                      # Result output
│
├── pkg/
│   └── specrextest/
│       └── main.go                        # Thin TestMain helper for go test integration
│
└── testdata/
    ├── scenarios/
    └── fixtures/
```

> `internal/mockbackend/backend.go` is the seam. Everything above it is backend-agnostic forever.

---

## CLI Commands

```
specrex generate [--pkg ./...] [--backend testify] [--out specrex_gen]
    Walk package pattern, extract exported interfaces, invoke backend codegen.

specrex scaffold [--scenario name] [--usecase pkg.Func]
    Emit YAML stubs for scenario + fixtures if they don't already exist.

specrex run [--scenario path/to/scenario.yaml] [--mode standalone|gotest] [--backend testify]
    Compile scenario IR, validate types, execute, assert, report.
```

---

## Phased Implementation

### Phase 1 — Type Kernel + CLI Skeleton

**Goal:** Establish the foundation everything else depends on.

Deliverables:
- `cmd/specrex` with `generate`, `scaffold`, `run` subcommands stubbed
- `internal/typekernel`: load a Go package, extract exported interfaces and method signatures into normalized schema
- `internal/ir`: define all IR structs — backend-agnostic, no testify types
- Unit tests for Type Kernel against a fixture package under `testdata/`

Exit criterion: Binary builds; Type Kernel correctly enumerates interfaces from a sample package.

---

### Phase 2 — MockBackend Interface + Testify Implementation

**Goal:** Define the abstraction seam and wire the first concrete backend.

Deliverables:
- `internal/mockbackend/backend.go`: `MockBackend` interface, `BoundMock` opaque type
- `internal/mockbackend/testify/`: implement `Generate` (delegates to mockery), `Setup` (translates `MockPlan` → `On/Return`), `Assert`
- `specrex generate` wired end-to-end through the backend interface
- Generated mocks compile and satisfy their target interfaces

Exit criterion: `specrex generate --pkg ./testdata/...` produces mockery-generated structs via the backend abstraction. Swapping the backend requires zero engine changes.

---

### Phase 3 — YAML Compiler + Fixture System

**Goal:** Parse and validate YAML against the Type Kernel; close the testify runtime type gap.

Deliverables:
- `internal/compiler/scenario_compiler.go`: YAML → validated `ScenarioIR`
- `internal/compiler/fixture_compiler.go`: YAML → `ConstructionPlan`
- `internal/compiler/validator.go`: validate method names, argument types, return types against Type Kernel — errors here prevent `MockBackend.Setup` from ever being called with bad types
- `internal/engine/materializer.go`: construct Go instances from `ConstructionPlan`
- `specrex scaffold` wired

Exit criterion: Invalid method name in YAML produces a clear compile-time error. Valid scenario compiles cleanly.

---

### Phase 4 — Execution Engine

**Goal:** Execute a compiled `ScenarioIR` against a real usecase.

Deliverables:
- `internal/engine/instance.go`: `ScenarioInstance` lifecycle
- `internal/engine/statestore.go`: isolated call history, counters, variables
- `internal/engine/resolver.go`: predicate matching → specificity scoring → deterministic tie-breaking
- `internal/engine/engine.go`: calls `MockBackend.Setup`, runs usecase, calls `MockBackend.Assert`
- `specrex run --mode standalone` wired

Exit criterion: A scenario with one usecase call and one mocked dependency executes deterministically and the backend's assertion passes.

---

### Phase 5 — Assertions + Reporting

**Goal:** Make failures meaningful.

Deliverables:
- Assertion DSL in YAML: `expect.called`, `expect.return`, `expect.state`, `expect.not_called`
- Assertion evaluation after execution, in addition to backend's own `Assert`
- `internal/runner/report.go`: structured diff-style failure output
- Exit codes: 0 pass, 1 assertion failure, 2 compile/config error

Exit criterion: Failing assertion produces actionable output. Passing scenario exits 0.

---

### Phase 6 — `go test` Integration

**Goal:** Hook into standard Go test tooling.

Deliverables:
- `internal/runner/gotest.go`: wraps scenario execution as `testing.T` subtests
- `pkg/specrextest/`: `TestMain` helper that discovers and runs `.specrex.yaml` files
- `specrex run --mode gotest`: generates a thin `_test.go` wiring the above

Exit criterion: `go test ./...` discovers and runs Specrex scenarios. Failures appear as standard test failures.

---

### Phase 7 — Programmatic Go API

**Goal:** Let developers write Specrex scenarios in Go, not just YAML.

Deliverables:
- `pkg/specrextest/`: expose `Scenario`, `Fixture`, `Mock` builder types
- Builders produce the same `ScenarioIR` the YAML compiler produces — same engine, same guarantees
- YAML becomes one input format among two, not the only one

Exit criterion: A scenario written in Go produces identical execution results to its YAML equivalent.

---

### Phase 8 — Hardening + Determinism Audit

**Goal:** Enforce guarantees structurally.

Deliverables:
- Audit all components for global mutable state
- Resolver tie-breaking: stable ordering enforced (method name + call index as final tiebreaker)
- Parallel execution stress test: 1000 runs of the same scenario, assert identical results
- Optional: native MockBackend if adoption warrants it

Exit criterion: Zero flakes across 1000 parallel runs on the `testdata/` suite.

---

## Key Design Decisions & Rationale

**MockBackend abstraction over direct testify dependency.** The engine is written once. The v1 testify/mockery backend gives an immediate "built on solid foundations" story. A native backend in v2 is a drop-in swap. Users never touch the backend directly.

**Type Kernel validation closes the testify runtime gap.** Raw testify defers type errors to runtime panics. Specrex's Scenario Compiler validates argument and return types against the Type Kernel before `Setup` is ever called — giving scenario-compile-time safety even with the testify backend.

**IR is backend-agnostic.** No testify types appear in `ScenarioIR`, `MockPlan`, or `RuleSet`. This is what makes the backend swap possible without touching core logic.

**Explicit generate step.** Mirrors the `sqlc generate` / `mockery` pattern Go developers already know. No invisible side effects.

**YAML skeletons, not full generation.** Full generation produces meaningless test data. Skeletons give structure; humans provide semantic intent.

**YAML and Go API produce the same IR.** The engine has one execution path. Adding the Go API in Phase 7 is additive, not a rewrite.