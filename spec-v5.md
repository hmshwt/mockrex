# mockrex — Specification & Phased Implementation Plan

**Version:** 5.0  
**Audience:** Junior engineers building this tool from scratch  
**Status:** Authoritative — supersedes all previous spec versions and discussion notes

---

## Table of Contents

1. [What Is This Tool?](#1-what-is-this-tool)
2. [Why Build It?](#2-why-build-it)
3. [Core Concepts (Read First)](#3-core-concepts-read-first)
4. [Full End-to-End Example](#4-full-end-to-end-example)
5. [Architecture Overview](#5-architecture-overview)
6. [Repository Layout](#6-repository-layout)
7. [Phased Implementation Plan](#7-phased-implementation-plan)
   - [Phase 1 — CLI Shell & Interface Loader](#phase-1--cli-shell--interface-loader)
   - [Phase 2 — Struct Detector & Builder Generator](#phase-2--struct-detector--builder-generator)
   - [Phase 3 — YAML Fixture File & Builder Runtime](#phase-3--yaml-fixture-file--builder-runtime)
   - [Phase 4 — Mock Code Generator](#phase-4--mock-code-generator)
   - [Phase 5 — YAML Scenario Runner](#phase-5--yaml-scenario-runner)
   - [Phase 6 — ApplyFixtures Code Generator](#phase-6--applyfixtures-code-generator)
   - [Phase 7 — Call Recording & Assertion](#phase-7--call-recording--assertion)
   - [Phase 8 — gofakeit Integration & Random Fixtures](#phase-8--gofakeit-integration--random-fixtures)
   - [Phase 9 — Polish, Config File & CI Integration](#phase-9--polish-config-file--ci-integration)
8. [YAML File Formats Reference](#8-yaml-file-formats-reference)
9. [Generated Code Reference](#9-generated-code-reference)
10. [Design Decisions & Rationale](#10-design-decisions--rationale)
11. [Known Constraints, Non-Goals & Future Ideas](#11-known-constraints-non-goals--future-ideas)

---

## 1. What Is This Tool?

`mockrex` is a **code generator and testing framework** for Go applications that follow a hexagonal (ports-and-adapters) architecture. Its single focus is making use-case testing effortless.

It does four things:

**A. Generates typed mock implementations** of your Go port interfaces. These live inside the same package as the interface so they can reference unexported types.

**B. Detects the entity structs used in your port methods** and generates a typed builder for each one, so you can construct test data either in YAML or programmatically in Go without writing repetitive struct literals.

**C. Loads fixture definitions from `fixtures.yaml`** and unmarshals them into real typed Go structs via the generated builders — no hand-written constructor functions needed.

**D. Loads test scenarios from YAML files** and wires named fixtures to generated mocks automatically, so adding a new test scenario is writing a few lines of YAML with zero Go code.

The primary consumer is developers writing unit tests for use-case logic. A secondary consumer is AI agents and QA engineers who need to add test scenarios without understanding the full Go codebase.

---

## 2. Why Build It?

### The problem with existing approaches

In a hexagonal architecture, every use-case function depends on one or more interfaces (called "ports"). Testing a use-case means constructing mocks for all its dependencies and configuring what each mock method should return for that test scenario.

With `testify/mock`, this looks like:

```go
func TestGetUser_HappyPath(t *testing.T) {
    repo := new(MockUserRepo)
    repo.On("GetUser", mock.Anything, "user-123").Return(&entity.User{
        ID: "user-123", Name: "Alice",
    }, nil)
    svc := NewUserService(repo)
    user, err := svc.GetUser(ctx, "user-123")
    // assertions...
}
```

Problems with this at scale:

- Fixture data (`&entity.User{...}`) is duplicated across many test files with slight inconsistencies.
- Adding a new field to `entity.User` means hunting down every struct literal.
- `mock.On("GetUser", ...)` uses string-keyed method names — typos are silent until the test panics.
- No standard way for QA or AI agents to add scenarios without writing and compiling Go code.
- Every new entity type needs a hand-written fixture constructor file — boilerplate that mockrex can generate.

### What mockrex gives you instead

After running `mockrex -packages ./internal/domain/ports/...` once, the developer:

1. Defines named fixtures in `test/fixtures.yaml` (data only, no Go code):

```yaml
# test/fixtures.yaml
users:
  validUserA:
    id: "user-123"
    name: "Alice"
    role: "member"
    active: true
  adminUser:
    id: "admin-001"
    name: "Bob"
    role: "admin"
    active: true
payments:
  validCard:
    id: "pay-001"
    amount: 5000
    currency: "USD"
    status: "pending"
```

2. Writes test scenarios in YAML referencing those fixture names:

```yaml
# test/scenarios/user_service/get_user_test.yaml
- name: "Happy path — existing user"
  input:
    user_id: "user-123"
  fixtures:
    UserRepo.GetUser: "users.validUserA"
  expect_output:
    id: "user-123"
    name: "Alice"

- name: "User not found"
  input:
    user_id: "unknown-id"
  fixtures:
    UserRepo.GetUser: "users.notFound"
  expect_error:
    message_contains: "not found"
```

3. Never writes another fixture constructor function by hand. Never writes a mock struct by hand. `go test ./...` does the rest.

---

## 3. Core Concepts (Read First)

Read this section carefully before touching any code.

### 3.1 Ports (Interfaces)

In hexagonal architecture, a "port" is a Go interface representing an external dependency (database, payment gateway, email service, etc). They typically live in a package like `internal/domain/ports/`.

```go
// internal/domain/ports/user/repo.go
package user

type UserRepo interface {
    GetUser(ctx context.Context, id string) (*entity.User, error)
    SaveUser(ctx context.Context, u *entity.User) error
}
```

### 3.2 Why In-Package Generation for Mocks (Critical)

The generator emits mock files **inside the same package as the interface** — not in a separate `mocks/` package with a different package name.

This is non-negotiable because of Go's visibility rules: if an interface method signature uses an unexported type (a name starting with a lowercase letter), only code in the same package can reference it. A mock in a different package would fail to compile.

```go
package user

type userID struct { val string } // unexported — invisible outside this package

type UserRepo interface {
    GetByID(ctx context.Context, id userID) (*User, error) // uses unexported type
}
```

The generator places files at `<pkgdir>/mocks/gen_mocks.go` with `package user` at the top (same package name as the source).

### 3.3 Two Mock Modes: Typed vs. Universal

The generator supports two modes. It picks the right one automatically per interface.

**Typed mode** (used when an interface has unexported types in its method signatures):

Generates per-interface, compile-time safe mocks with strongly typed function fields. All type errors are caught at compile time. Must be in-package because of the unexported type rules above.

```go
mock := portmocks.NewUserRepoMock(t)
mock.SetGetUserReturn(builders.Users("validUserA"), nil)
```

**Universal (quick) mode** (used when all types in the interface are exported):

Generates a single `UniversalMock` struct that dispatches by method name at runtime. Type mismatches are caught at test runtime, not compile time. Enables the fastest YAML-first onboarding.

```go
mock := portmocks.NewUniversalMock(t)
mock.SetReturn("GetUser", builders.Users("validUserA"), nil)
```

**How the generator decides:**

```
Does any method on the interface use an unexported type?
  YES → typed mock (required — universal cannot compile in this case)
  NO  → universal mock (default), unless --typed flag is passed
```

You can override to always use typed mocks with `force_typed: true` in `mockrex.yaml` or the `--typed` flag.

> **For junior engineers:** When in doubt about which mode you have, look at the generated file. Typed mode produces `type UserRepoMock struct` with individual `FooFn` fields. Universal mode produces `type UniversalMock struct` with a `map[string]interface{}` inside.

### 3.4 Struct Detection (Scoped to Port Methods)

After scanning interfaces, the generator does a second pass: it collects every struct type that appears as a parameter or return value in any port method signature. These are the entity types that need builders.

For example, if `UserRepo.GetUser` returns `*entity.User`, then `entity.User` is detected and a builder is generated for it.

**Scope is intentionally narrow:** only structs referenced in port method signatures get builders. The generator does not scan your entire codebase for all exported structs. This keeps the output focused on what's actually needed for use-case testing. See Section 11 for notes on future expansion.

### 3.5 Generated Builders

For each detected struct, the generator emits a typed builder in `test/builders/gen_builders.go`. A builder lets you construct a struct field-by-field, either from YAML data or programmatically in Go.

```go
// test/builders/gen_builders.go — DO NOT EDIT

// UserBuilder constructs entity.User instances for use in tests.
type UserBuilder struct {
    v entity.User
}

func NewUserBuilder() *UserBuilder {
    return &UserBuilder{}
}

func (b *UserBuilder) WithID(v string) *UserBuilder    { b.v.ID = v; return b }
func (b *UserBuilder) WithName(v string) *UserBuilder  { b.v.Name = v; return b }
func (b *UserBuilder) WithRole(v string) *UserBuilder  { b.v.Role = v; return b }
func (b *UserBuilder) WithActive(v bool) *UserBuilder  { b.v.Active = v; return b }
func (b *UserBuilder) Build() *entity.User             { c := b.v; return &c }

// FromMap populates the builder from a string-keyed map (used by the fixture loader).
func (b *UserBuilder) FromMap(m map[string]interface{}) (*UserBuilder, error) { ... }
```

The `FromMap` method is what allows `fixtures.yaml` data to be unmarshalled into a typed struct. The fixture loader calls `FromMap` at test startup, so by the time your test runs, it has a real `*entity.User` — not a raw map.

### 3.6 fixtures.yaml — The Fixture Definition File

This file is hand-authored (once) by the developer and lives at `test/fixtures.yaml`. It defines all named test data. It is **not** generated.

```yaml
# test/fixtures.yaml
users:
  validUserA:
    id: "user-123"
    name: "Alice"
    role: "member"
    active: true
  adminUser:
    id: "admin-001"
    name: "Bob"
    role: "admin"
    active: true
  notFound:    # special sentinel: nil value — triggers "not found" error path in ApplyFixtures
payments:
  validCard:
    id: "pay-001"
    amount: 5000
    currency: "USD"
```

The top-level key (`users`, `payments`) maps to the builder type (determined by convention: `users` → `UserBuilder`, `payments` → `PaymentBuilder`). This mapping is configurable in `mockrex.yaml`.

The generated fixture loader reads this file once at test startup and stores the results as typed Go structs in a registry. Scenario YAML then references fixtures by name (`users.validUserA`) and the loader resolves them.

### 3.7 Programmatic Builder API

If you prefer writing test setup in Go rather than YAML, the generated builders are fully usable without any YAML:

```go
// In a Go test — no YAML needed
user := builders.NewUserBuilder().
    WithID("user-123").
    WithName("Alice").
    WithRole("member").
    WithActive(true).
    Build()

mock.SetGetUserReturn(user, nil)
```

This is useful for tests that need dynamic data (computed values, loops, random data) that are awkward to express in YAML. Both approaches (YAML fixture file and programmatic builder) produce the same typed `*entity.User` — they are interchangeable.

### 3.8 Fixture Reference Notation

In YAML scenarios, fixtures are referenced as `<category>.<fixtureName>`:

- `users.validUserA` → looks up the `validUserA` entry under `users` in `fixtures.yaml` → returns `*entity.User`
- `payments.validCard` → looks up `validCard` under `payments` → returns `*entity.Payment`

The category name must match a top-level key in `fixtures.yaml` and must be mapped to a builder type in `mockrex.yaml`.

### 3.9 Scenario Execution Flow

When a scenario YAML is executed:

1. At test startup, `fixtures.yaml` is loaded once and all entries are unmarshalled into typed structs via their builders. The results are stored in an in-memory registry.
2. The test binary loads the scenario YAML file.
3. Each scenario's `input` block is unmarshalled into the use-case's input struct.
4. Each fixture reference in the `fixtures` block is resolved from the in-memory registry and passed to the appropriate mock setter via the generated `ApplyFixtures` function.
5. The use-case function is called with the constructed mock and the input.
6. The output (or error) is matched against `expect_output`, `expect_output_fields`, or `expect_error`.

---

## 4. Full End-to-End Example

This section shows the complete picture — from interface to test output — so you understand what all the pieces produce together.

### Step 0: Your domain interface and entity (hand-written, never generated)

```go
// internal/domain/ports/user/repo.go
package user

import (
    "context"
    "github.com/yourorg/app/internal/entity"
)

type UserRepo interface {
    GetUser(ctx context.Context, id string) (*entity.User, error)
    SaveUser(ctx context.Context, u *entity.User) error
}
```

```go
// internal/entity/user.go
package entity

type User struct {
    ID     string
    Name   string
    Role   string
    Active bool
}
```

### Step 1: Run mockrex

```bash
mockrex -packages ./internal/domain/ports/...
```

The generator does two things:

- Scans interfaces → emits `gen_mocks.go` and `apply_fixtures.go` per interface package
- Scans struct types used in those interfaces → emits `test/builders/gen_builders.go`

### Step 2: Generated builder (DO NOT EDIT)

```go
// test/builders/gen_builders.go
// Code generated by mockrex — DO NOT EDIT.
package builders

import "github.com/yourorg/app/internal/entity"

// UserBuilder constructs *entity.User values for use in tests.
type UserBuilder struct {
    v entity.User
}

func NewUserBuilder() *UserBuilder { return &UserBuilder{} }

func (b *UserBuilder) WithID(v string) *UserBuilder    { b.v.ID = v; return b }
func (b *UserBuilder) WithName(v string) *UserBuilder  { b.v.Name = v; return b }
func (b *UserBuilder) WithRole(v string) *UserBuilder  { b.v.Role = v; return b }
func (b *UserBuilder) WithActive(v bool) *UserBuilder  { b.v.Active = v; return b }

// Build returns a pointer to a fresh copy of the built value.
// Every call to Build returns a different pointer.
func (b *UserBuilder) Build() *entity.User {
    c := b.v
    return &c
}

// FromMap populates the builder from a string-keyed map.
// Keys must match the snake_case field names (e.g. "id", "name", "active").
// Called by the fixture loader when reading fixtures.yaml. You rarely need to call this directly.
func (b *UserBuilder) FromMap(m map[string]interface{}) (*UserBuilder, error) {
    if v, ok := m["id"].(string); ok {
        b.v.ID = v
    }
    if v, ok := m["name"].(string); ok {
        b.v.Name = v
    }
    if v, ok := m["role"].(string); ok {
        b.v.Role = v
    }
    if v, ok := m["active"].(bool); ok {
        b.v.Active = v
    }
    return b, nil
}
```

### Step 3: Write fixtures.yaml (hand-written, one-time)

```yaml
# test/fixtures.yaml
users:
  validUserA:
    id: "user-123"
    name: "Alice"
    role: "member"
    active: true
  adminUser:
    id: "admin-001"
    name: "Bob"
    role: "admin"
    active: true
  notFound:    # nil sentinel — ApplyFixtures treats this as a "not found" error return
```

### Step 4: Generated mock (DO NOT EDIT)

```go
// internal/domain/ports/user/mocks/gen_mocks.go
// Code generated by mockrex — DO NOT EDIT.
package user

import (
    "context"
    "sync"
    "testing"
    "github.com/yourorg/app/internal/entity"
)

type UserRepoMock struct {
    t  *testing.T
    mu sync.RWMutex

    GetUserFn  func(ctx context.Context, id string) (*entity.User, error)
    SaveUserFn func(ctx context.Context, u *entity.User) error

    GetUserCalls  []UserRepoMock_GetUser_Call
    SaveUserCalls []UserRepoMock_SaveUser_Call
}

type UserRepoMock_GetUser_Call struct {
    Ctx context.Context
    ID  string
}

type UserRepoMock_SaveUser_Call struct {
    Ctx  context.Context
    User *entity.User
}

func NewUserRepoMock(t *testing.T) *UserRepoMock {
    return &UserRepoMock{t: t}
}

func (m *UserRepoMock) GetUser(ctx context.Context, id string) (*entity.User, error) {
    m.mu.Lock()
    m.GetUserCalls = append(m.GetUserCalls, UserRepoMock_GetUser_Call{Ctx: ctx, ID: id})
    m.mu.Unlock()
    if m.GetUserFn == nil {
        m.t.Fatalf("UserRepoMock.GetUser called but GetUserFn is not set.\n" +
            "Set it with: mock.SetGetUserReturn(user, err)")
    }
    return m.GetUserFn(ctx, id)
}

func (m *UserRepoMock) SaveUser(ctx context.Context, u *entity.User) error {
    m.mu.Lock()
    m.SaveUserCalls = append(m.SaveUserCalls, UserRepoMock_SaveUser_Call{Ctx: ctx, User: u})
    m.mu.Unlock()
    if m.SaveUserFn == nil {
        m.t.Fatalf("UserRepoMock.SaveUser called but SaveUserFn is not set.")
    }
    return m.SaveUserFn(ctx, u)
}

func (m *UserRepoMock) SetGetUserReturn(u *entity.User, err error) {
    m.GetUserFn = func(_ context.Context, _ string) (*entity.User, error) {
        return u, err
    }
}

func (m *UserRepoMock) SetSaveUserReturn(err error) {
    m.SaveUserFn = func(_ context.Context, _ *entity.User) error {
        return err
    }
}
```

### Step 5: Generated ApplyFixtures (DO NOT EDIT)

```go
// internal/domain/ports/user/mocks/apply_fixtures.go
// Code generated by mockrex — DO NOT EDIT.
package user

import (
    "fmt"
    "testing"
    "github.com/yourorg/app/test/builders"
)

// ApplyFixtures wires fixture references from a YAML scenario onto a UserRepoMock.
// fixtureMap keys are "Interface.Method" strings. Values are "category.fixtureName" strings.
// Fixtures are resolved from the in-memory registry populated at test startup from fixtures.yaml.
func ApplyFixtures(t *testing.T, mock *UserRepoMock, fixtureMap map[string]string) error {
    for key, ref := range fixtureMap {
        switch key {
        case "UserRepo.GetUser":
            if ref == "users.notFound" {
                mock.SetGetUserReturn(nil, fmt.Errorf("user not found"))
                continue
            }
            u, err := builders.ResolveUser(ref)
            if err != nil {
                return fmt.Errorf("ApplyFixtures: %w", err)
            }
            mock.SetGetUserReturn(u, nil)
        case "UserRepo.SaveUser":
            mock.SetSaveUserReturn(nil)
        default:
            return fmt.Errorf("ApplyFixtures: unknown fixture key %q — check your YAML", key)
        }
    }
    return nil
}
```

### Step 6: Write a scenario YAML (hand-written, as many as you like)

```yaml
# test/scenarios/user_service/get_user_test.yaml
- name: "Happy path — get existing user"
  input:
    user_id: "user-123"
  fixtures:
    UserRepo.GetUser: "users.validUserA"
  expect_output:
    id: "user-123"
    name: "Alice"

- name: "Not found — repo returns error"
  input:
    user_id: "unknown-999"
  fixtures:
    UserRepo.GetUser: "users.notFound"
  expect_error:
    message_contains: "not found"

- name: "Partial match — only check role"
  input:
    user_id: "admin-001"
  fixtures:
    UserRepo.GetUser: "users.adminUser"
  expect_output_fields:
    role: "admin"
```

### Step 7: Hand-write the test runner (once per use-case package)

```go
// internal/usecases/user/get_user_test.go
package user_test

import (
    "context"
    "testing"
    "github.com/yourorg/app/internal/usecases/user"
    portmocks "github.com/yourorg/app/internal/domain/ports/user/mocks"
    "github.com/yourorg/app/internal/testrunner"
)

func TestGetUser_Scenarios(t *testing.T) {
    testrunner.RunScenarios(t, "../../test/scenarios/user_service/get_user_test.yaml",
        func(t *testing.T, sc testrunner.Scenario) {
            mock := portmocks.NewUserRepoMock(t)
            if err := portmocks.ApplyFixtures(t, mock, sc.Fixtures); err != nil {
                t.Fatal(err)
            }
            svc := user.NewGetUserUseCase(mock)
            var input user.GetUserInput
            sc.UnmarshalInput(t, &input)
            output, err := svc.Execute(context.Background(), input)
            sc.Assert(t, output, err)
        })
}
```

Alternatively, using the programmatic builder API in a plain Go test:

```go
func TestGetUser_ProgrammaticBuilder(t *testing.T) {
    mock := portmocks.NewUserRepoMock(t)
    user := builders.NewUserBuilder().
        WithID("user-123").
        WithName("Alice").
        WithRole("member").
        WithActive(true).
        Build()
    mock.SetGetUserReturn(user, nil)

    svc := user.NewGetUserUseCase(mock)
    output, err := svc.Execute(context.Background(), user.GetUserInput{UserID: "user-123"})
    // standard assertions...
}
```

### What the output looks like

```
--- PASS: TestGetUser_Scenarios/Happy_path_—_get_existing_user (0.00s)
--- PASS: TestGetUser_Scenarios/Not_found_—_repo_returns_error (0.00s)
--- PASS: TestGetUser_Scenarios/Partial_match_—_only_check_role (0.00s)
```

---

## 5. Architecture Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                    Developer / AI Agent / QA                     │
│          writes fixtures.yaml and scenario YAML files           │
└──────────────┬────────────────────────┬────────────────────────-┘
               │                        │
               ▼                        ▼
┌──────────────────────┐   ┌────────────────────────────────────┐
│  test/fixtures.yaml  │   │  test/scenarios/**/*.yaml          │
│  named entity data   │   │  name, input, fixtures, expect_*   │
└──────────┬───────────┘   └──────────────────┬─────────────────┘
           │ loaded once at startup            │ loaded per test
           ▼                                   ▼
┌──────────────────────────────────────────────────────────────────┐
│                internal/testrunner (library)                      │
│     LoadFixtures, RunScenarios, UnmarshalInput, Assert           │
└───────┬──────────────────────────────────────────┬───────────────┘
        │ calls ApplyFixtures                       │ runs use-case
        ▼                                           ▼
┌─────────────────────┐              ┌──────────────────────────┐
│  <pkgdir>/mocks/    │              │  internal/usecases/      │
│  gen_mocks.go       │◄─implements─►│  (hand-written)          │
│  apply_fixtures.go  │              │                          │
│  (GENERATED)        │              └──────────────────────────┘
└─────────────────────┘
        ▲
        │ resolves typed structs via
        │
┌─────────────────────┐
│  test/builders/     │
│  gen_builders.go    │
│  (GENERATED)        │
└─────────────────────┘
        ▲
        │ generated by scanning port method signatures
        │
┌─────────────────────┐
│  cmd/mockrex        │
│  (CLI binary)       │
│                     │
│  internal/mockrex/  │
│    loader.go        │
│    analyze.go       │  ← interface pass + struct pass
│    templates/       │
│    writer.go        │
│    config.go        │
└─────────────────────┘
```

**What is generated vs hand-written:**

| File | Who writes it |
|------|---------------|
| `internal/domain/ports/**/*.go` (interfaces) | Developer, by hand |
| `internal/entity/*.go` (structs) | Developer, by hand |
| `internal/domain/ports/**/mocks/gen_mocks.go` | **Generated** by mockrex |
| `internal/domain/ports/**/mocks/apply_fixtures.go` | **Generated** by mockrex |
| `test/builders/gen_builders.go` | **Generated** by mockrex |
| `test/fixtures.yaml` | Developer, by hand (once — add entries as needed) |
| `test/scenarios/**/*.yaml` | Developer, AI agent, or QA |
| `internal/testrunner/*.go` | Developer, by hand (once, reused) |
| `internal/usecases/**/*_test.go` | Developer, by hand (once per use-case) |

---

## 6. Repository Layout

```
/ (repo root)
  cmd/
    mockrex/
      main.go                        # CLI entrypoint — thin wrapper only

  internal/
    mockrex/                         # generator library (not user-facing)
      loader.go                      # uses golang.org/x/tools/go/packages
      analyze.go                     # interface pass + struct pass
      writer.go                      # renders templates, runs goimports, writes files
      config.go                      # parses CLI flags and mockrex.yaml
      templates/
        mock.tmpl                    # typed mock template
        universal_mock.tmpl          # universal mock template
        apply_fixtures.tmpl          # apply_fixtures.go template
        builders.tmpl                # gen_builders.go template

    domain/
      ports/
        user/
          repo.go                    # interfaces (hand-written)
          mocks/
            gen_mocks.go             # GENERATED — DO NOT EDIT
            apply_fixtures.go        # GENERATED — DO NOT EDIT
        payment/
          gateway.go
          mocks/
            gen_mocks.go             # GENERATED
            apply_fixtures.go        # GENERATED

    entity/
      user.go                        # domain structs (hand-written)
      payment.go

    usecases/
      user/
        get_user.go                  # use-case logic (hand-written)
        get_user_test.go             # test runner (hand-written once)

    testrunner/
      runner.go                      # RunScenarios, LoadFixtures, Assert helpers

  test/
    fixtures.yaml                    # named fixture data (hand-written, one file)
    builders/
      gen_builders.go                # GENERATED — typed builders for all port entity types
    scenarios/
      user_service/
        get_user_test.yaml
        create_user_test.yaml
      payment_service/
        charge_card_test.yaml

  examples/
    mockapp/                         # standalone Go module for generator E2E tests
      go.mod
      internal/ports/
        order.go
      usecases/
        place_order.go
      test/
        fixtures.yaml
        scenarios/
          place_order_test.yaml

  mockrex.yaml                       # optional project-level config
  scripts/
    ci-gen.sh
```

---

## 7. Phased Implementation Plan

Each phase is self-contained. It must compile, pass its own tests, and not break previous phases before you move on.

---

### Phase 1 — CLI Shell & Interface Loader

**Goal:** Build a `cmd/mockrex` binary that loads Go packages, finds all interfaces, and prints what it found. No code generation yet.

**Deliverables:**

- `cmd/mockrex/main.go` — CLI with flag parsing
- `internal/mockrex/config.go` — flag and config structs
- `internal/mockrex/loader.go` — loads packages using `golang.org/x/tools/go/packages`
- `internal/mockrex/analyze.go` — walks loaded packages, finds interfaces, extracts method signatures
- `examples/mockapp/` — minimal Go module with 2-3 sample interfaces to test against

**CLI flags for this phase:**

```
mockrex -packages ./internal/...
mockrex -packages ./internal/... -dry-run
```

**What `-dry-run` prints:**

```
Found interface: github.com/org/app/internal/domain/ports/user.UserRepo
  Methods:
    GetUser(ctx context.Context, id string) (*entity.User, error)
    SaveUser(ctx context.Context, u *entity.User) error

Found struct (via port method): github.com/org/app/internal/entity.User
  Fields: ID string, Name string, Role string, Active bool
```

**Implementation notes for `loader.go`:**

```go
cfg := &packages.Config{
    Mode: packages.NeedName | packages.NeedTypes | packages.NeedSyntax |
          packages.NeedImports | packages.NeedDeps | packages.NeedModule,
    Tests: false,
}
pkgs, err := packages.Load(cfg, patterns...)
```

**Implementation notes for `analyze.go`:**

The analyzer runs two passes over the loaded packages:

**Pass 1 — Interface detection:** For each package, iterate `pkg.Types.Scope().Names()`, look up each name, and check if its underlying type is `*types.Interface`. Collect all methods via `iface.NumMethods()` and `iface.Method(i)`. Note: only `type X interface { ... }` declarations are detected. Structs with methods are not interfaces and will not be found.

**Pass 2 — Struct detection:** For each method found in Pass 1, inspect every parameter and return type. If the underlying type is a `*types.Struct` and the type name is exported, record it as a struct that needs a builder. Collect all exported fields for that struct.

Define these types to carry the extracted data through the pipeline:

```go
type InterfaceInfo struct {
    PackagePath   string
    PackageName   string
    PackageDir    string
    Name          string
    Methods       []MethodInfo
    HasUnexported bool  // true if any method uses unexported types — drives mock mode selection
}

type MethodInfo struct {
    Name      string
    Params    []ParamInfo
    Results   []ParamInfo
    Signature string
}

type ParamInfo struct {
    Name     string
    TypeExpr string
}

type StructInfo struct {
    PackagePath string
    PackageName string
    PackageDir  string
    Name        string
    Fields      []FieldInfo
}

type FieldInfo struct {
    Name     string  // e.g. "ID", "Name"
    TypeExpr string  // e.g. "string", "bool", "int"
    YAMLKey  string  // snake_case version, e.g. "id", "name" — used in FromMap and fixtures.yaml
}
```

**Phase 1 test scenarios:**

```
TestLoadPackages_FindsInterfaces
TestLoadPackages_ExtractsMethods
TestLoadPackages_HandlesUnexportedTypes    — sets HasUnexported=true
TestLoadPackages_DetectsStructsInMethods  — entity.User found via UserRepo.GetUser return type
TestLoadPackages_IgnoresNonPortStructs    — structs not in port methods are not collected
TestLoadPackages_EmptyPackage
TestLoadPackages_InvalidPattern
```

---

### Phase 2 — Struct Detector & Builder Generator

**Goal:** Using the `StructInfo` data from Phase 1, generate `test/builders/gen_builders.go` with a typed builder per detected struct. This phase produces the foundational component that everything else depends on.

**Deliverables:**

- `internal/mockrex/templates/builders.tmpl`
- Logic in `writer.go` to emit `test/builders/gen_builders.go`
- `test/builders/` package in `examples/mockapp`

**What each generated builder contains:**

For each detected struct `Foo` in package `pkg`:

1. A `FooBuilder` struct wrapping a `pkg.Foo` value field.
2. `NewFooBuilder() *FooBuilder` — constructor.
3. One `WithXxx(v T) *FooBuilder` setter per exported field — returns `b` for chaining.
4. `Build() *pkg.Foo` — returns a pointer to a fresh copy. Every call to `Build()` returns a different pointer; never the same shared value.
5. `FromMap(m map[string]interface{}) (*FooBuilder, error)` — populates the builder from a string-keyed map using snake_case keys. This is what the fixture loader calls when reading `fixtures.yaml`.
6. A package-level `ResolveXxx(ref string) (*pkg.Foo, error)` function that looks up a fixture name in the in-memory registry (populated by Phase 3) and returns a typed struct.

**`FromMap` implementation notes:**

`FromMap` handles only the field types that can appear in `fixtures.yaml` YAML values. For Phase 2, support: `string`, `bool`, `int`, `int64`, `float64`. For pointer fields, wrap in a pointer if non-nil. For unsupported types, skip with a `// TODO` comment in the generated code.

YAML unmarshalling via `gopkg.in/yaml.v3` produces `map[string]interface{}` where numeric types are `int` for integers and `float64` for decimals. `FromMap` must handle this.

**`ResolveXxx` implementation:**

```go
// ResolveUser looks up a fixture by "category.name" reference and returns a *entity.User.
// The in-memory registry is populated by LoadFixtures at test startup.
func ResolveUser(ref string) (*entity.User, error) {
    fixtureRegistry.mu.RLock()
    v, ok := fixtureRegistry.users[ref]
    fixtureRegistry.mu.RUnlock()
    if !ok {
        return nil, fmt.Errorf("fixture %q not found — is it defined in fixtures.yaml?", ref)
    }
    c := *v
    return &c, nil // return a fresh copy, not the stored pointer
}
```

The `fixtureRegistry` is a package-level var in `gen_builders.go`, populated by `LoadFixtures` (Phase 3).

**Phase 2 test scenarios:**

```
TestBuilder_WithMethods_SetFields
TestBuilder_Build_ReturnsFreshPointer   — two Build() calls return different pointers
TestBuilder_Build_DoesNotShareState     — mutating one built value doesn't affect another
TestBuilder_FromMap_AllSupportedTypes
TestBuilder_FromMap_IgnoresUnknownKeys  — extra keys in map don't error
TestBuilder_FromMap_WrongType_ReturnsError
TestGenerate_BuildersCompile            — run mockrex on examples/mockapp, go build the output
TestGenerate_Idempotent                 — run twice, output is byte-for-byte identical
```

---

### Phase 3 — YAML Fixture File & Builder Runtime

**Goal:** Implement `LoadFixtures` — the function that reads `fixtures.yaml` at test startup and populates the in-memory registry in `gen_builders.go`. After this phase, `builders.ResolveUser("users.validUserA")` works.

**Deliverables:**

- `internal/testrunner/fixtures.go` — `LoadFixtures` function
- `test/fixtures.yaml` for `examples/mockapp`
- `mockrex.yaml` fixture type map (maps category name to builder type)

**`LoadFixtures` function:**

```go
// internal/testrunner/fixtures.go

// LoadFixtures reads the fixtures.yaml file at path and populates the builder registries.
// Call this once in TestMain before any tests run.
//
// Example:
//   func TestMain(m *testing.M) {
//       if err := testrunner.LoadFixtures("../../test/fixtures.yaml"); err != nil {
//           log.Fatal(err)
//       }
//       os.Exit(m.Run())
//   }
func LoadFixtures(path string) error {
    data, err := os.ReadFile(path)
    if err != nil {
        return fmt.Errorf("LoadFixtures: cannot read %q: %w", path, err)
    }

    // Top-level is map[category]map[fixtureName]map[string]interface{}
    var raw map[string]map[string]map[string]interface{}
    if err := yaml.Unmarshal(data, &raw); err != nil {
        return fmt.Errorf("LoadFixtures: invalid YAML in %q: %w", path, err)
    }

    for category, entries := range raw {
        for name, fields := range entries {
            ref := category + "." + name
            if fields == nil {
                // nil entry is a sentinel — register as nil so ApplyFixtures can
                // detect it and return the appropriate "not found" error
                if err := builders.RegisterNil(ref); err != nil {
                    return fmt.Errorf("LoadFixtures: %w", err)
                }
                continue
            }
            if err := builders.RegisterFromMap(ref, category, fields); err != nil {
                return fmt.Errorf("LoadFixtures: entry %q: %w", ref, err)
            }
        }
    }
    return nil
}
```

**`RegisterFromMap` in `gen_builders.go`:**

The generator emits a `RegisterFromMap` function that dispatches on the category name and calls the appropriate builder's `FromMap`:

```go
// RegisterFromMap is called by LoadFixtures for each non-nil entry in fixtures.yaml.
// category must be a known category name (e.g. "users", "payments").
func RegisterFromMap(ref, category string, fields map[string]interface{}) error {
    switch category {
    case "users":
        b, err := NewUserBuilder().FromMap(fields)
        if err != nil {
            return err
        }
        fixtureRegistry.mu.Lock()
        fixtureRegistry.users[ref] = b.Build()
        fixtureRegistry.mu.Unlock()
    case "payments":
        b, err := NewPaymentBuilder().FromMap(fields)
        if err != nil {
            return err
        }
        fixtureRegistry.mu.Lock()
        fixtureRegistry.payments[ref] = b.Build()
        fixtureRegistry.mu.Unlock()
    default:
        return fmt.Errorf("unknown fixture category %q — add it to fixture_builder_map in mockrex.yaml", category)
    }
    return nil
}
```

**Category-to-builder mapping in `mockrex.yaml`:**

The generator needs to know which builder type to use for each category name. This is configured once:

```yaml
# mockrex.yaml
fixture_builder_map:
  users:    "*entity.User"
  payments: "*entity.Payment"
```

The generator uses this map when emitting the `RegisterFromMap` switch statement.

**`TestMain` pattern:**

Every test package that uses YAML scenarios must call `LoadFixtures` before tests run:

```go
// internal/usecases/user/testmain_test.go
package user_test

import (
    "log"
    "os"
    "testing"
    "github.com/yourorg/app/internal/testrunner"
)

func TestMain(m *testing.M) {
    if err := testrunner.LoadFixtures("../../test/fixtures.yaml"); err != nil {
        log.Fatalf("failed to load fixtures: %v", err)
    }
    os.Exit(m.Run())
}
```

**Phase 3 test scenarios:**

```
TestLoadFixtures_PopulatesRegistry
  — load a fixtures.yaml with 2 user entries
  — call builders.ResolveUser("users.validUserA")
  — assert returns correct *entity.User with expected fields

TestLoadFixtures_NilSentinel_RegistersAsNil
  — fixtures.yaml entry with no fields (nil)
  — builders.ResolveUser("users.notFound") returns nil, nil (no error)
  — ApplyFixtures detects nil and sets the mock to return an error

TestLoadFixtures_UnknownCategory_ReturnsError
TestLoadFixtures_MissingFile_ReturnsDescriptiveError
TestLoadFixtures_InvalidYAML_ReturnsDescriptiveError

TestResolve_FreshCopyEachTime
  — call ResolveUser twice for the same ref
  — assert returned pointers are different addresses

TestResolve_UnknownRef_ReturnsDescriptiveError
```

**Phase 3+ Enhancement: Fixture-based builder constructors**

Once Phase 3 is complete, add overloaded builder constructors that accept fixture references:

```go
// NewUserBuilderFromFixture creates a UserBuilder pre-populated from a named fixture.
func NewUserBuilderFromFixture(fixtureRef string) (*UserBuilder, error) {
    fixture, err := ResolveUser(fixtureRef)
    if err != nil {
        return nil, err
    }
    if fixture == nil {
        return &UserBuilder{}, // nil sentinel - empty builder
    }
    return &UserBuilder{v: *fixture}, nil
}
```

This enables patterns like:
```go
// Start from AdminUser fixture, override active field
admin := builders.NewUserBuilderFromFixture("users.AdminUser")
admin.WithActive(false)

// Mix of fixture-based and manual construction
user := builders.NewUserBuilder().WithID("custom-123")
```

**Implementation note:** The fixture registry must be initialized (via `LoadFixtures`) before calling these constructors.

---

### Phase 4 — Mock Code Generator

**Goal:** Generate `gen_mocks.go` for each found interface. The generated file must compile and implement the interface. No fixture wiring yet.

**Deliverables:**

- `internal/mockrex/templates/mock.tmpl` — typed mock template
- `internal/mockrex/templates/universal_mock.tmpl` — universal mock template
- `internal/mockrex/writer.go` — renders template, runs `goimports`, writes file
- Updates to `cmd/mockrex/main.go` to write files

**Typed mock — contents for each interface `FooBar`:**

1. `FooBarMock` struct with `t *testing.T`, `mu sync.RWMutex`, one `FooFn` func field per method, one `FooCalls` slice per method.
2. `FooBarMock_Foo_Call` struct per method (input params only, not return values).
3. `NewFooBarMock(t *testing.T) *FooBarMock` constructor.
4. Interface method implementations that record the call and delegate to `FooFn`, calling `t.Fatalf` with a clear message if the `Fn` is not set.
5. `SetFooFn(fn)` and `SetFooReturn(vals...)` setter helpers per method.

**Universal mock — contents:**

```go
type UniversalMock struct {
    t        *testing.T
    mu       sync.RWMutex
    handlers map[string]interface{}
    calls    map[string][]interface{}
}

func NewUniversalMock(t *testing.T) *UniversalMock { ... }
func (m *UniversalMock) SetReturn(method string, values ...interface{}) { ... }
func (m *UniversalMock) SetHandler(method string, fn interface{}) { ... }
func (m *UniversalMock) call(method string, args ...interface{}) []interface{} { ... }
```

Plus a generated typed stub per method that calls `m.call(...)` and unpacks return values with type assertions. These type assertions panic at runtime if the fixture returns the wrong type — this is the known tradeoff of universal mode documented in Section 3.3.

**Mode selection:**

```go
func selectTemplate(info InterfaceInfo, cfg Config) string {
    if info.HasUnexported || cfg.ForceTyped {
        return "templates/mock.tmpl"
    }
    return "templates/universal_mock.tmpl"
}
```

**Template strategy:**

Use `text/template`, embed with `//go:embed`, pipe output through `golang.org/x/tools/imports` (goimports) for automatic import resolution.

Templates must handle: variadic params, multiple return values, `context.Context` first param convention, `error` last return value convention.

**Writer behavior:**

- Output path: `<pkgDir>/mocks/gen_mocks.go`
- Create `mocks/` directory if it doesn't exist.
- Overwrite if already exists.
- Always include header: `// Code generated by mockrex — DO NOT EDIT.`

**Phase 4 test scenarios:**

```
TestGenerate_TypedMock_Compiles
TestGenerate_UniversalMock_Compiles
TestGenerate_AutoDetect_UnexportedForcesTyped
TestGenerate_MockImplementsInterface        — compile-time: var _ ports.UserRepo = (*UserRepoMock)(nil)
TestGenerate_TypedMock_FatalfWhenFnNotSet
TestGenerate_TypedMock_SetterSetsReturn
TestGenerate_UniversalMock_WrongType_PanicsAtRuntime
TestGenerate_CallsRecorded
TestGenerate_Idempotent
```

---

### Phase 5 — YAML Scenario Runner

**Goal:** Build `internal/testrunner` — the library that loads scenario YAML files, runs each as a subtest, and provides assertion helpers.

**Deliverables:**

- `internal/testrunner/runner.go` — `RunScenarios`, `LoadScenarios`, `Scenario` type
- `internal/testrunner/assert.go` — `Assert`, full equality, partial field matching

**Scenario struct:**

```go
type Scenario struct {
    Name               string                 `yaml:"name"`
    Input              map[string]interface{} `yaml:"input"`
    Fixtures           map[string]string      `yaml:"fixtures"`
    ExpectOutput       map[string]interface{} `yaml:"expect_output"`
    ExpectOutputFields map[string]interface{} `yaml:"expect_output_fields"`
    ExpectError        *ErrorExpectation      `yaml:"expect_error"`
    ExpectCalls        map[string]int         `yaml:"expect_calls"`
}

type ErrorExpectation struct {
    Type            string `yaml:"type"`
    MessageContains string `yaml:"message_contains"`
}
```

**Validation rules (enforced at load time):**

- `name` required, non-empty.
- `expect_output` and `expect_output_fields` mutually exclusive.
- `expect_error` and any `expect_output*` mutually exclusive.
- Scenario with none of the expect fields is valid (smoke test) but emits a `t.Log` warning.

**`UnmarshalInput`:** marshals `Input` to JSON then unmarshals into a typed struct pointer (YAML → JSON → struct).

**`Assert`:** checks `ExpectError`, then `ExpectOutput` (full deep-equal), then `ExpectOutputFields` (dot-path partial match). See spec-v3 for the `assertFullEqual` and `assertPartialFields` implementation details — these are unchanged.

**`RunScenarios`:**

```go
func RunScenarios(t *testing.T, yamlPath string, execute func(t *testing.T, sc Scenario)) {
    t.Helper()
    scenarios, err := LoadScenarios(yamlPath)
    if err != nil {
        t.Fatalf("RunScenarios: failed to load %q: %v", yamlPath, err)
    }
    for _, sc := range scenarios {
        sc := sc
        t.Run(sc.Name, func(t *testing.T) {
            execute(t, sc)
        })
    }
}
```

**Phase 5 test scenarios:**

```
TestLoadScenarios_ParsesValidYAML
TestLoadScenarios_MutualExclusivity_ExpectOutputAndFields
TestLoadScenarios_MissingName
TestScenario_UnmarshalInput_TypedStruct
TestAssert_FullEquality_Pass
TestAssert_FullEquality_Fail_PrintsDiff
TestAssert_PartialFields_Pass
TestAssert_PartialFields_NestedPath
TestAssert_PartialFields_ArrayIndex
TestAssert_PartialFields_MissingPath_Fails
TestAssert_ErrorExpectation_Pass
TestAssert_ErrorExpectation_WrongMessage_Fails
TestRunScenarios_RunsEachAsSubtest
```

---

### Phase 6 — ApplyFixtures Code Generator

**Goal:** Generate `apply_fixtures.go` — the bridge between YAML fixture references and typed mock setters. After this phase the full end-to-end YAML flow works.

**Deliverables:**

- `internal/mockrex/templates/apply_fixtures.tmpl`
- Updates to `analyze.go` to map method return types to builder resolver functions
- Updates to `writer.go` to emit `apply_fixtures.go`
- End-to-end test in `examples/mockapp`

**What `apply_fixtures.go` contains:**

For each interface method that returns a domain entity, a case in the `ApplyFixtures` switch:

```go
case "UserRepo.GetUser":
    if ref == "" {
        // empty ref treated as "not configured" — skip
        continue
    }
    u, err := builders.ResolveUser(ref)
    if err != nil {
        return fmt.Errorf("ApplyFixtures: %w", err)
    }
    if u == nil {
        // nil sentinel — fixture was defined as nil in fixtures.yaml (e.g. "notFound")
        mock.SetGetUserReturn(nil, fmt.Errorf("user not found"))
        continue
    }
    mock.SetGetUserReturn(u, nil)
```

**How the generator knows which resolver to call:**

Via `fixture_builder_map` in `mockrex.yaml` (same map defined in Phase 3). The generator reads the return type of each method, looks it up in the map, and emits the corresponding `builders.ResolveXxx` call. If a return type is not in the map, the generator emits a `TODO` comment.

**Phase 6 test scenarios:**

```
TestApplyFixtures_WiresCorrectMock
TestApplyFixtures_NilSentinel_SetsErrorReturn
TestApplyFixtures_UnknownKey_ReturnsDescriptiveError
TestApplyFixtures_UnknownFixtureRef_ReturnsDescriptiveError
TestEndToEnd_YAMLToTestResult
  — load examples/mockapp fixtures.yaml + scenario YAML
  — run RunScenarios against the mockapp use-case
  — assert all scenarios pass
```

---

### Phase 7 — Call Recording & Assertion

**Goal:** Add assertion helpers to generated mocks so tests can assert that methods were called the right number of times with the right arguments. Add `expect_calls` support to the scenario runner.

**Deliverables:**

- Finalise call recording in `mock.tmpl` (scaffolded in Phase 4)
- Add `AssertXxxCalledTimes`, `AssertXxxNotCalled`, `AssertXxxCalledWith` to each generated mock
- Add `AssertCalls` helper to `apply_fixtures.go`
- `expect_calls` support in `Scenario` (already in the struct from Phase 5 — wire it up here)

**Generated assertion methods (typed mock):**

```go
func (m *UserRepoMock) AssertGetUserCalledTimes(t *testing.T, n int) {
    t.Helper()
    m.mu.RLock()
    got := len(m.GetUserCalls)
    m.mu.RUnlock()
    if got != n {
        t.Errorf("UserRepoMock.GetUser: expected %d calls, got %d", n, got)
    }
}

func (m *UserRepoMock) AssertGetUserNotCalled(t *testing.T) {
    t.Helper()
    m.AssertGetUserCalledTimes(t, 0)
}

func (m *UserRepoMock) AssertGetUserCalledWith(t *testing.T, id string) {
    t.Helper()
    m.mu.RLock()
    calls := m.GetUserCalls
    m.mu.RUnlock()
    if len(calls) == 0 {
        t.Errorf("UserRepoMock.GetUser: never called")
        return
    }
    last := calls[len(calls)-1]
    if last.ID != id {
        t.Errorf("UserRepoMock.GetUser: last call had id=%q, want %q", last.ID, id)
    }
}
```

**Generated `AssertCalls` in `apply_fixtures.go`:**

```go
func AssertCalls(t *testing.T, mock *UserRepoMock, callExpectations map[string]int) {
    t.Helper()
    for method, n := range callExpectations {
        switch method {
        case "UserRepo.GetUser":
            mock.AssertGetUserCalledTimes(t, n)
        case "UserRepo.SaveUser":
            mock.AssertSaveUserCalledTimes(t, n)
        default:
            t.Errorf("AssertCalls: unknown method %q", method)
        }
    }
}
```

**Phase 7 test scenarios:**

```
TestCallRecording_RecordsArgs
TestCallRecording_ThreadSafe        — 10 goroutines calling mock concurrently
TestAssertCalledTimes_Pass
TestAssertCalledTimes_Fail_PrintsCount
TestAssertCalledWith_Pass
TestAssertCalledWith_FailsWhenNeverCalled
TestYAML_ExpectCalls_Pass
TestYAML_ExpectCalls_FailsWhenCountWrong
```

---

### Phase 8 — gofakeit Integration & Random Fixtures

**Goal:** Allow `fixtures.yaml` entries to use `fake:` directives that produce randomised but realistic values via `gofakeit`, gated behind a build tag.

**Deliverables:**

- `fake:` value directive support in `fixtures.yaml`
- `test/builders/gen_fake_builders.go` (build tag: `faketest`) — fake field resolvers
- `SetFakeSeed` helper
- Documentation on seeded vs random usage

**`fake:` directive in `fixtures.yaml`:**

Any field value can be replaced with a `fake:` directive instead of a literal value:

```yaml
# test/fixtures.yaml
users:
  randomUser:
    id:
      fake: uuid
    name:
      fake: name
    role: "member"    # literal values and fake: values can be mixed
    active: true
```

The fixture loader recognises `map[string]interface{}` values with a single `fake` key and calls the corresponding `gofakeit` function. Supported directives in Phase 8: `uuid`, `name`, `email`, `word`, `sentence`, `int`, `float`.

**Build tag pattern:**

```go
//go:build faketest

package builders

import "github.com/brianvoe/gofakeit/v6"

var fakeResolvers = map[string]func() interface{}{
    "uuid":     func() interface{} { return gofakeit.UUID() },
    "name":     func() interface{} { return gofakeit.Name() },
    "email":    func() interface{} { return gofakeit.Email() },
    "word":     func() interface{} { return gofakeit.Word() },
    "sentence": func() interface{} { return gofakeit.Sentence(5) },
    "int":      func() interface{} { return gofakeit.Int() },
    "float":    func() interface{} { return gofakeit.Float64() },
}

func SetFakeSeed(seed int64) {
    gofakeit.Seed(seed)
}
```

When the `faketest` build tag is not present, `fake:` directives in `fixtures.yaml` return an error at `LoadFixtures` time with a clear message: `"fake: directives require the faketest build tag: go test -tags faketest ./..."`.

**Usage in YAML scenario:**

```yaml
- name: "Random user — only assert role"
  input:
    user_id: "any"
  fixtures:
    UserRepo.GetUser: "users.randomUser"
  expect_output_fields:
    role: "member"
    active: true
```

**Caveats to document:**

Always seed when using `fake:` directives in CI: call `builders.SetFakeSeed(42)` in `TestMain`. Prefer `expect_output_fields` over `expect_output` for fixtures using `fake:` values, since the full output will change each run.

**Phase 8 test scenarios:**

```
TestFakeDirective_BuildTagGated         — without faketest tag, fake: returns error at load time
TestFakeDirective_ReturnsNonNilValue
TestFakeDirective_WithSeed_Deterministic
TestFakeDirective_MixedLiteralAndFake
TestFakeDirective_UnknownDirective_ReturnsError
```

---

### Phase 9 — Polish, Config File & CI Integration

**Goal:** Production-ready CLI with config file support, `go:generate` injection, CI drift detection, and fixture drift checking.

**Deliverables:**

- `mockrex.yaml` config file support
- `--insert-go-generate` flag
- `--check-fixtures` flag
- `scripts/ci-gen.sh`
- `examples/mockapp` fully fleshed out
- `README.md`

**`mockrex.yaml` full format:**

```yaml
packages:
  - ./internal/domain/ports/...

output_template: "{{.PkgDir}}/mocks/gen_mocks.go"
builders_output: "test/builders/gen_builders.go"
fixtures_file:   "test/fixtures.yaml"

# Maps YAML category names to the Go struct type they build.
# The generator uses this to emit RegisterFromMap and ResolveXxx functions.
fixture_builder_map:
  users:    "*entity.User"
  payments: "*entity.Payment"

exclude_interfaces:
  - "InternalHelper"

# Force typed mocks for all interfaces, even if all types are exported.
# Default: false (auto-detect)
force_typed: false

insert_go_generate: true
```

**Config loading precedence (highest to lowest):**
1. CLI flags
2. `mockrex.yaml` in current directory
3. Built-in defaults

**`--check-fixtures` behavior:**

Scans all scenario YAML files and `fixtures.yaml`, then prints a drift report:

```
$ mockrex --check-fixtures

Fixture drift report:
  MISSING (referenced in scenarios but not defined in fixtures.yaml):
    users.suspendedUser — test/scenarios/user_service/get_user_test.yaml line 14

  UNUSED (defined in fixtures.yaml but never referenced in any scenario):
    payments.expiredCard

  OK: 12 fixture references are valid.
```

Use `--check-fixtures-strict` to fail (exit 1) on unused fixtures.

**CI script:**

```bash
#!/usr/bin/env bash
# scripts/ci-gen.sh
set -euo pipefail

echo "Running mockrex..."
go run ./cmd/mockrex

echo "Checking for uncommitted generated file changes..."
if ! git diff --exit-code -- '*/mocks/gen_mocks.go' '*/mocks/apply_fixtures.go' 'test/builders/gen_builders.go'; then
    echo ""
    echo "ERROR: Generated files are out of date."
    echo "Run 'go generate ./...' locally and commit the updated files."
    exit 1
fi

echo "Checking fixture drift..."
go run ./cmd/mockrex --check-fixtures

echo "OK — all generated files are up to date."
```

**`examples/mockapp` requirements:**

- At least 2 interfaces — one with all exported types (universal mock), one with an unexported type (typed mock).
- At least 6 YAML scenarios: happy path, error path (using nil sentinel), partial match, call count assertion, programmatic builder usage, random fixture.
- A `TestMain` that calls `testrunner.LoadFixtures` and (when built with `faketest`) `builders.SetFakeSeed(42)`.
- Runnable with `go test ./...` from within `examples/mockapp/`.

**Phase 9 test scenarios:**

```
TestConfigFile_LoadsDefaults
TestConfigFile_CLIFlagsOverrideFile
TestConfigFile_ForceTyped_OverridesAutoDetect
TestInsertGoGenerate_AddsComment
TestInsertGoGenerate_Idempotent
TestCheckFixtures_ReportsMissingRef
TestCheckFixtures_ReportsUnusedFixture
TestCheckFixtures_Strict_FailsOnUnused
TestCIScript_DetectsDrift
TestMockApp_AllScenariosPass
TestMockApp_UnexportedTypeInterface_Compiles
TestMockApp_ExportedOnlyInterface_UsesUniversalMock
```

---

## 8. YAML File Formats Reference

### fixtures.yaml

```yaml
# Top-level key = category name (must be in fixture_builder_map in mockrex.yaml)
users:

  # Named fixture — fields are snake_case versions of the Go struct field names
  validUserA:
    id: "user-123"
    name: "Alice"
    role: "member"
    active: true

  # Nil sentinel — no fields. ApplyFixtures detects this and returns an error from the mock.
  notFound:

  # fake: directive (requires faketest build tag)
  randomUser:
    id:
      fake: uuid
    name:
      fake: name
    role: "member"
    active: true

payments:
  validCard:
    id: "pay-001"
    amount: 5000
    currency: "USD"
    status: "pending"
```

### Scenario YAML

```yaml
- name: "Human-readable scenario name"           # REQUIRED

  input:                                          # REQUIRED (can be empty {})
    field_name: value

  fixtures:                                       # OPTIONAL
    "InterfaceName.MethodName": "category.fixtureName"

  # Choose ONE of the three expect blocks:
  expect_output:                                  # full deep-equal match
    field: value

  expect_output_fields:                           # partial match — dot-path keys
    "field": value
    "nested.field": value
    "array[0]": value

  expect_error:
    type: "*mypackage.NotFoundError"              # OPTIONAL
    message_contains: "not found"                 # OPTIONAL

  expect_calls:                                   # OPTIONAL
    "InterfaceName.MethodName": 1
```

**Mutual exclusivity rules:**

| `expect_output` | `expect_output_fields` | `expect_error` | Valid? |
|:-:|:-:|:-:|:-:|
| ✓ | | | ✓ |
| | ✓ | | ✓ |
| | | ✓ | ✓ |
| | | | ✓ (smoke test, emits warning) |
| ✓ | ✓ | | ✗ ERROR |
| ✓ | | ✓ | ✗ ERROR |
| | ✓ | ✓ | ✗ ERROR |

---

## 9. Generated Code Reference

### test/builders/gen_builders.go

| Element | Description |
|---------|-------------|
| `type XxxBuilder struct` | One per detected entity struct. Wraps the struct value. |
| `func NewXxxBuilder() *XxxBuilder` | Constructor. |
| `func (b) WithFoo(v T) *XxxBuilder` | One per exported field. Returns `b` for chaining. |
| `func (b) Build() *pkg.Xxx` | Returns a pointer to a fresh copy. Never the same pointer twice. |
| `func (b) FromMap(m map[string]interface{}) (*XxxBuilder, error)` | Populates from snake_case map. Called by fixture loader. |
| `func ResolveXxx(ref string) (*pkg.Xxx, error)` | Looks up named fixture from in-memory registry. Returns fresh copy. |
| `func RegisterFromMap(ref, category string, fields map[string]interface{}) error` | Called by `LoadFixtures`. Dispatches to correct builder by category. |
| `func RegisterNil(ref string) error` | Registers a nil sentinel fixture. |

### <pkgdir>/mocks/gen_mocks.go (typed mode)

| Element | Description |
|---------|-------------|
| `type XxxMock struct` | One per interface. Contains `t`, `mu`, `FooFn` fields, `FooCalls` slices. |
| `type XxxMock_Foo_Call struct` | One per method. Input params only. |
| `func NewXxxMock(t) *XxxMock` | Constructor. Always use this. |
| `func (m) Foo(args) returns` | Interface implementation. Records call, delegates to FooFn. |
| `func (m) SetFooFn(fn)` | Sets full handler function. |
| `func (m) SetFooReturn(vals...)` | Sets fixed-return wrapper. |
| `func (m) AssertFooCalledTimes(t, n)` | Asserts exact call count. |
| `func (m) AssertFooNotCalled(t)` | Asserts zero calls. |
| `func (m) AssertFooCalledWith(t, args...)` | Asserts most recent call args. |

### <pkgdir>/mocks/gen_mocks.go (universal mode)

| Element | Description |
|---------|-------------|
| `type UniversalMock struct` | Runtime-dispatched via `map[string]interface{}`. |
| `func NewUniversalMock(t) *UniversalMock` | Constructor. Pass `nil` for `t` in YAML-only usage. |
| `func (m) SetReturn(method, vals...)` | Sets fixed return values by method name. |
| `func (m) SetHandler(method, fn)` | Sets full handler func by method name. |
| `func (m) Foo(args) returns` | Typed stub — calls `m.call("Foo", ...)` and type-asserts results. |
| `func (m) AssertCalledTimes(t, method, n)` | Asserts call count by method name. |

### <pkgdir>/mocks/apply_fixtures.go

| Element | Description |
|---------|-------------|
| `func ApplyFixtures(t, mock, fixtureMap)` | Resolves fixture references and wires them to mock setters. Handles nil sentinels. |
| `func AssertCalls(t, mock, callExpectations)` | Checks `expect_calls` counts from scenario YAML. |

---

## 10. Design Decisions & Rationale

**Why generate builders instead of hand-written constructors?**
Hand-written constructors are boilerplate. Every new entity field means updating every constructor. The generator detects fields from the struct definition directly — add a field to `entity.User`, re-run `mockrex`, and the builder gains a new `WithXxx` method automatically. `fixtures.yaml` entries with the new field just work; entries without it get the zero value.

**Why `fixtures.yaml` instead of fixture constructor functions?**
Fixture data is data, not logic. Keeping it in YAML means QA engineers and AI agents can add new named fixtures without writing or understanding Go code. The generator handles the unmarshalling into typed structs via `FromMap` — the author of `fixtures.yaml` only thinks about field values.

**Why `test/builders/` instead of in-package with the entity?**
Builders are test-only artifacts. Placing them in `test/builders/` keeps them out of the entity package's import graph and makes it clear they are not production code. Because entity structs used in ports are all-exported (they must be, to cross package boundaries), in-package placement is not required for access reasons.

**Why in-package generation for mocks?**
Go's visibility rules require it when interface methods use unexported types. See Section 3.2.

**Why two mock modes?**
Typed mocks catch type mismatches at compile time but require more generated code. Universal mocks enable the fastest YAML-first onboarding but surface type errors at runtime. Auto-detect picks the right mode per interface. See Section 3.3.

**Why function fields instead of `testify/mock`?**
Function fields are compile-time safe. `testify/mock`'s string-keyed `On/Return` pattern only fails at runtime.

**Why `LoadFixtures` in `TestMain` instead of per-test?**
`fixtures.yaml` is read once and all entries unmarshalled into the registry at startup. This is faster than re-reading and re-unmarshalling on every test. The registry returns fresh copies on each `Resolve` call, so tests are still isolated.

**Why `fake:` directives in `fixtures.yaml` instead of a separate random fixture file?**
Mixing literal and fake values in the same fixture definition is cleaner than maintaining two parallel fixture files. The build tag keeps `gofakeit` out of non-test and non-faketest binaries.

---

## 11. Known Constraints, Non-Goals & Future Ideas

**Current constraints:**

- Interfaces using generic type parameters (`Repo[T any]`) are not supported. Add after Phase 9 is stable.
- Methods returning more than one domain entity (e.g. `GetUserAndProfile() (*User, *Profile, error)`) require a manual `ApplyFixtures` case. The generator emits a `TODO` comment.
- `expect_error.type` matches Go type names as strings, not via reflection. It is a convenience check, not a guarantee.
- Universal mocks use `reflect` for handler dispatch — type mismatches are runtime panics, not compile errors.
- `FromMap` supports only basic scalar field types (`string`, `bool`, `int`, `int64`, `float64`). Nested structs, slices, and maps in entity fields require manual handling or a future enhancement.

**Non-Goals (explicitly out of scope):**

- HTTP/gRPC level integration testing
- Test parallelism management beyond thread-safe call recording
- IDE plugin or LSP integration
- Replacing `go test`
- Mocking third-party interfaces directly (define your own wrapper interfaces)

**Future ideas (not in scope now, but the right next steps if the tool is adopted):**

- **Full-codebase struct detection:** Currently the struct pass only detects types appearing in port method signatures. A future mode could scan all exported structs across the codebase and generate builders for all of them — useful for teams who want builders for value objects, DTOs, and response types beyond ports.
- **Cross-package builder generation:** Builders currently go in a single `test/builders/` package. For very large codebases, per-domain builder packages (e.g. `test/builders/user/`, `test/builders/payment/`) may be preferable.
- **Nested struct support in `FromMap`:** Support `map[string]interface{}` values in `fixtures.yaml` for nested struct fields, with recursive `FromMap` calls.
- **Slice and map field support in builders:** Generate `WithXxxItem(v T) *XxxBuilder` appender methods for slice fields.
- **Fixture-based builder constructors:** Add overloaded `NewXxxBuilder(fixtureRef string)` constructors that pre-populate builders from named fixtures, enabling patterns like `builders.NewUserBuilder("AdminUser").WithActive(false)`. This combines fixture convenience with builder flexibility.
- **Fixture inheritance/composition:** Allow a `fixtures.yaml` entry to extend another entry with overrides, reducing duplication for near-identical fixtures.
- **LSP/IDE integration:** A language server plugin that autocompletes fixture names in scenario YAML files based on `fixtures.yaml`.

## 12. WARNING: Testing 'internal' Packages

When using `mockrex` to test codebases that utilize Go's `internal` directory mechanism, be aware of strict path-based visibility constraints. 

Go's `internal` packages are only accessible to code within the same module tree. If you attempt to run integration tests against a copied or isolated version of your application (e.g., in a temporary directory for CI), Go will treat the new path as a different internal boundary, causing compilation failures.

**Recommendation**: 
1. Avoid using `internal/` packages within your example/test harness applications.
2. If testing `internal` code is required, perform these tests within the main repository where the visibility boundary is respected, rather than in an isolated copy.

