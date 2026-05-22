# genmock — Specification & Phased Implementation Plan

**Version:** 4.0  
**Audience:** Junior engineers building this tool from scratch  
**Status:** Authoritative — supersedes spec-v3.md and all discussion notes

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
   - [Phase 2 — Mock Code Generator](#phase-2--mock-code-generator)
   - [Phase 3 — Fixture Registry & Constructor Pattern](#phase-3--fixture-registry--constructor-pattern)
   - [Phase 4 — YAML Scenario Runner](#phase-4--yaml-scenario-runner)
   - [Phase 5 — ApplyFixtures Code Generator](#phase-5--applyfixtures-code-generator)
   - [Phase 6 — Call Recording & Assertion](#phase-6--call-recording--assertion)
   - [Phase 7 — gofakeit Integration & Random Fixtures](#phase-7--gofakeit-integration--random-fixtures)
   - [Phase 8 — Polish, Config File & CI Integration](#phase-8--polish-config-file--ci-integration)
8. [YAML Scenario Schema Reference](#8-yaml-scenario-schema-reference)
9. [Generated Code Reference](#9-generated-code-reference)
10. [Design Decisions & Rationale](#10-design-decisions--rationale)
11. [Known Constraints & Non-Goals](#11-known-constraints--non-goals)

---

## 1. What Is This Tool?

`genmock` is a **code generator and testing framework** for Go applications that follow a hexagonal (ports-and-adapters) architecture.

It does three things:

**A. Generates typed mock implementations** of your Go interfaces. These live inside the same package as the interface so they can reference unexported types.

**B. Provides a fixture registry pattern** where you define reusable test data objects (e.g. "a valid user", "a declined payment") once, name them, and reference them by name in tests.

**C. Loads test scenarios from YAML files** and wires named fixtures to generated mocks automatically, so adding a new test scenario is a matter of writing a few lines of YAML — no Go code needed.

The primary consumer is developers writing unit tests for use-case logic. A secondary consumer is AI agents that need to generate test scenarios without needing to understand the full codebase.

---

## 2. Why Build It?

### The problem with existing approaches

In a hexagonal architecture, every use-case function depends on one or more interfaces (called "ports"). Testing a use-case means constructing mocks for all its dependencies and configuring what each mock method should return for that test scenario.

With `testify/mock`, this looks like:

```go
// For every test:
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
- Fixture data (the `&entity.User{...}` struct literal) is duplicated across many test files with slight inconsistencies.
- Adding a new field to `entity.User` means hunting down every struct literal.
- `mock.On("GetUser", ...)` uses string-keyed method names — typos are silent, only caught at runtime.
- There is no standard way for a QA engineer or AI agent to add a test scenario without writing Go code.

### What genmock gives you instead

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

The test scenarios are data. The fixture `"users.validUserA"` is defined once in `test/fixtures/users.go` and reused across hundreds of scenarios. The mock wiring is generated, strongly typed, and compile-time safe.

---

## 3. Core Concepts (Read First)

Read this section carefully before touching any code.

### 3.1 Ports (Interfaces)

In hexagonal architecture, a "port" is a Go interface that represents an external dependency (database, payment gateway, email service, etc). They typically live in a package like `internal/domain/ports/`.

```go
// internal/domain/ports/user/repo.go
package user

type UserRepo interface {
    GetUser(ctx context.Context, id string) (*entity.User, error)
    SaveUser(ctx context.Context, u *entity.User) error
}
```

### 3.2 Why In-Package Generation (Critical)

The generator emits mock files **inside the same package as the interface** — not in a separate `mocks/` package with a different package name.

This is non-negotiable because of Go's visibility rules: if an interface method signature uses an unexported type (a type whose name starts with a lowercase letter), only code inside the same package can reference that type. A mock in a different package would fail to compile.

Example:
```go
package user

type userID struct { val string } // unexported — invisible outside this package

type UserRepo interface {
    GetByID(ctx context.Context, id userID) (*User, error) // uses unexported type
}
```

A mock file in `package user` (even if physically in a `mocks/` subdirectory) can reference `userID`. A mock file in `package mocks` cannot.

The generator places files at `<pkgdir>/mocks/gen_mocks.go` with `package user` at the top (same package name as the source, different directory).

### 3.3 Per-Method Function Fields

Generated mocks use the "function field" pattern rather than `testify/mock`'s string-based `On/Return`. Each method on the interface becomes a function-typed field on the mock struct:

```go
type UserRepoMock struct {
    t         *testing.T
    GetUserFn func(ctx context.Context, id string) (*entity.User, error)
}

func (m *UserRepoMock) GetUser(ctx context.Context, id string) (*entity.User, error) {
    if m.GetUserFn == nil {
        m.t.Fatalf("UserRepoMock.GetUser called but GetUserFn is not set")
    }
    return m.GetUserFn(ctx, id)
}
```

Tests set these directly or via generated helper setters:
```go
mock.GetUserFn = func(ctx context.Context, id string) (*entity.User, error) {
    return fixtures.NewValidUserA(), nil
}
// or via setter helper:
mock.SetGetUserReturn(fixtures.NewValidUserA(), nil)
```

### 3.4 Fixture Registry

A fixture is a named constructor function for a test entity. All fixtures for a domain entity type live in one file. Example for `entity.User`:

```go
// test/fixtures/users.go
package fixtures

var Users = map[string]func() *entity.User{
    "validUserA": NewValidUserA,
    "adminUser":  NewAdminUser,
    "notFound":   nil, // special sentinel: triggers "not found" error path
}

func NewValidUserA() *entity.User {
    return &entity.User{ID: "user-123", Name: "Alice", Role: "member"}
}

func CloneUser(u *entity.User) *entity.User {
    copy := *u
    return &copy
}
```

Fixtures always return **fresh instances** (constructors, never shared globals). Tests must never share fixture instances because concurrent tests mutate their own copies.

### 3.5 Fixture Reference Notation

In YAML scenarios, fixtures are referenced as `<registryName>.<fixtureName>`:

- `users.validUserA` → calls `fixtures.Users["validUserA"]()` → returns `*entity.User`
- `payments.cardDeclined` → calls `fixtures.Payments["cardDeclined"]()` → returns `*entity.Payment`

The registry name is the key in the central fixture map (defined once in `test/fixtures/registry.go`).

### 3.6 Two Mock Modes: Typed vs. Universal

> **New in v4.** The generator now supports two modes for emitting mocks. Understanding the difference is important before you start coding.

**Typed mode (default for interfaces with unexported types):**

Generates per-interface, compile-time safe mocks with strongly typed function fields and setter helpers. This is what spec-v3 described. The mock lives in the same package as the interface and can reference unexported types. All type errors are caught at compile time.

```go
// Typed mode — compile-time safe
mock := portmocks.NewUserRepoMock(t)
mock.SetGetUserReturn(fixtures.NewValidUserA(), nil)
```

**Quick mode (universal mock, default for exported-only interfaces):**

Generates a single package-level `UniversalMock` that stores handlers as `map[string]interface{}` and resolves them at runtime. This enables the fastest possible YAML-first onboarding — you can author fixtures and scenarios entirely in YAML with zero Go code beyond the initial test runner.

```go
// Quick mode — runtime assertions, zero boilerplate
mock := portmocks.NewUniversalMock()
mock.SetReturn("GetUser", fixtures.NewValidUserA(), nil)
```

**How the generator decides which mode to use:**

The generator inspects each interface's method signatures. If any method parameter or return type references an unexported type (a type starting with a lowercase letter that lives in the same package), the generator **must** emit a typed mock for that interface — a universal mock outside the package cannot compile.

If all types in all method signatures are exported, the generator emits a universal mock by default. You can override this with `--typed` to force typed mocks for all interfaces.

This is called **hybrid/auto-detect** mode and is the default behavior.

```
Interface uses unexported types?
  YES → always emit typed mock (in-package)
  NO  → emit universal mock by default, unless --typed flag is set
```

**Why not always use the universal mock?**

Two reasons:

1. **Unexported types:** If an interface uses unexported types, the universal mock cannot compile outside the package. This isn't a design choice — it's a hard Go language rule.

2. **Runtime vs. compile-time failures:** With a universal mock, if a fixture returns the wrong type (e.g. a `map` when the method expects a `*User`), the failure happens at runtime when the test runs — not when you compile. With a typed mock, the wrong type fails to compile immediately. For larger codebases, compile-time errors are much easier to track down.

When is the universal mock the right choice? When all your interface types are exported, your team is doing rapid YAML-first test authoring, and the faster onboarding is worth the tradeoff of later failure detection.

**Mocking third-party interfaces:**

You can use genmock on third-party interfaces if all their types are exported. However, the recommended approach is to define your own thin wrapper interfaces in your own package and mock those instead. This way you control the interface surface, and you're not tied to changes in the third-party library's API.

```go
// Define your own wrapper — don't mock stripe.Client directly
type PaymentProvider interface {
    Charge(ctx context.Context, req ChargeRequest) (ChargeResult, error)
}
```

### 3.7 Scenario Execution Flow

When a scenario YAML is executed:

1. The test binary loads the YAML file.
2. Each scenario's `input` block is unmarshalled into the use-case's input struct.
3. Each fixture reference in the `fixtures` block is resolved: the registry is looked up, the constructor called, and the result passed to the appropriate mock setter.
4. The use-case function is called with the mock and the input.
5. The output (or error) is matched against `expect_output`, `expect_output_fields`, or `expect_error`.

---

## 4. Full End-to-End Example

This section shows the complete picture — from interface to test output — so you understand what all the pieces produce together.

### Step 0: Your domain interface (hand-written, never generated)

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

### Step 1: Run genmock

```bash
genmock -packages ./internal/domain/ports/...
```

### Step 2: Generated mock (DO NOT EDIT)

```go
// internal/domain/ports/user/mocks/gen_mocks.go
// Code generated by genmock — DO NOT EDIT.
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

    GetUserFn func(ctx context.Context, id string) (*entity.User, error)
    SaveUserFn func(ctx context.Context, u *entity.User) error

    // Call recording
    GetUserCalls []UserRepoMock_GetUser_Call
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
        m.t.Fatalf("UserRepoMock.GetUser was called but GetUserFn is not set.\n"+
            "Set it with: mock.GetUserFn = func(...) { ... }\n"+
            "Or use: mock.SetGetUserReturn(user, err)")
    }
    return m.GetUserFn(ctx, id)
}

func (m *UserRepoMock) SaveUser(ctx context.Context, u *entity.User) error {
    m.mu.Lock()
    m.SaveUserCalls = append(m.SaveUserCalls, UserRepoMock_SaveUser_Call{Ctx: ctx, User: u})
    m.mu.Unlock()

    if m.SaveUserFn == nil {
        m.t.Fatalf("UserRepoMock.SaveUser was called but SaveUserFn is not set.")
    }
    return m.SaveUserFn(ctx, u)
}

// SetGetUserReturn is a convenience setter for the common case of returning fixed values.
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

### Step 3: Hand-write your fixtures (one-time per entity type)

```go
// test/fixtures/users.go
package fixtures

import "github.com/yourorg/app/internal/entity"

var Users = map[string]func() *entity.User{
    "validUserA": NewValidUserA,
    "adminUser":  NewAdminUser,
}

func NewValidUserA() *entity.User {
    return &entity.User{ID: "user-123", Name: "Alice", Role: "member", Active: true}
}

func NewAdminUser() *entity.User {
    return &entity.User{ID: "admin-001", Name: "Bob", Role: "admin", Active: true}
}

func CloneUser(u *entity.User) *entity.User {
    c := *u
    return &c
}
```

### Step 4: Write a scenario YAML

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

### Step 5: Generated ApplyFixtures helper (DO NOT EDIT)

```go
// internal/domain/ports/user/mocks/apply_fixtures.go
// Code generated by genmock — DO NOT EDIT.
package user

import (
    "fmt"
    "testing"
    "github.com/yourorg/app/test/fixtures"
)

// ApplyFixtures wires fixture references from a YAML scenario onto a UserRepoMock.
// fixtureMap keys are "Interface.Method" strings (e.g. "UserRepo.GetUser").
// fixtureMap values are "registry.name" strings (e.g. "users.validUserA").
func ApplyFixtures(t *testing.T, mock *UserRepoMock, fixtureMap map[string]string) error {
    for key, ref := range fixtureMap {
        switch key {
        case "UserRepo.GetUser":
            u, err := fixtures.ResolveUser(ref)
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

### Step 6: Hand-write the test runner (once per use-case package)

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
│                        Developer / AI Agent                      │
│                    writes YAML scenario files                    │
└───────────────────────────┬─────────────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────────────┐
│                   test/scenarios/*.yaml                          │
│          name, input, fixtures, expect_output/error             │
└───────────────────────────┬─────────────────────────────────────┘
                            │  loaded by
                            ▼
┌─────────────────────────────────────────────────────────────────┐
│               internal/testrunner (library)                      │
│    LoadScenarios, UnmarshalInput, Assert, RunScenarios          │
└───────┬───────────────────────────────────────────┬─────────────┘
        │ calls ApplyFixtures                        │ runs use-case
        ▼                                            ▼
┌───────────────────────┐              ┌─────────────────────────┐
│  <pkgdir>/mocks/      │              │  internal/usecases/     │
│  gen_mocks.go         │◄─implements─►│  (hand-written)         │
│  apply_fixtures.go    │              │                         │
│  (GENERATED)          │              └─────────────────────────┘
└───────────────────────┘
        ▲
        │ fixture constructors
        │
┌───────────────────────┐
│  test/fixtures/       │
│  users.go, etc.       │
│  (hand-written once)  │
└───────────────────────┘
        ▲
        │ generated by
        │
┌───────────────────────┐
│  cmd/genmock          │
│  (CLI binary)         │
│                       │
│  internal/genmock/    │
│    loader.go          │
│    analyze.go         │
│    templates/         │
│    writer.go          │
│    config.go          │
└───────────────────────┘
```

**What is generated vs hand-written:**

| File | Who writes it |
|------|---------------|
| `internal/domain/ports/**/*.go` (interfaces) | Developer, by hand |
| `internal/domain/ports/**/mocks/gen_mocks.go` | **Generated** by genmock |
| `internal/domain/ports/**/mocks/apply_fixtures.go` | **Generated** by genmock |
| `test/fixtures/*.go` | Developer, by hand (once per entity) |
| `test/scenarios/**/*.yaml` | Developer or AI agent |
| `internal/testrunner/*.go` | Developer, by hand (once, reused) |
| `internal/usecases/**/*_test.go` (the runner test) | Developer, by hand (once per use-case) |

---

## 6. Repository Layout

```
/ (repo root)
  cmd/
    genmock/
      main.go                      # CLI entrypoint — thin wrapper only

  internal/
    genmock/                       # generator library (not user-facing)
      loader.go                    # uses golang.org/x/tools/go/packages
      analyze.go                   # finds interfaces, extracts method signatures
      writer.go                    # writes and gofmt-formats generated files
      config.go                    # parses CLI flags and genmock.yaml
      templates/
        mock.tmpl                  # template for gen_mocks.go
        apply_fixtures.tmpl        # template for apply_fixtures.go

    domain/
      ports/
        user/
          repo.go                  # interfaces (hand-written)
          mocks/
            gen_mocks.go           # GENERATED — DO NOT EDIT
            apply_fixtures.go      # GENERATED — DO NOT EDIT
        payment/
          gateway.go               # interfaces (hand-written)
          mocks/
            gen_mocks.go           # GENERATED
            apply_fixtures.go      # GENERATED

    entity/
      user.go                      # domain structs (hand-written)
      payment.go

    usecases/
      user/
        get_user.go                # use-case logic (hand-written)
        get_user_test.go           # test runner that calls RunScenarios

    testrunner/
      runner.go                    # RunScenarios, LoadScenarios, Assert helpers

  test/
    fixtures/
      registry.go                  # central registry map: name -> resolver func
      users.go                     # NewValidUserA, CloneUser, var Users = ...
      payments.go                  # NewValidCard, var Payments = ...
    scenarios/
      user_service/
        get_user_test.yaml
        create_user_test.yaml
      payment_service/
        charge_card_test.yaml

  examples/
    mockapp/                       # standalone Go module for generator E2E tests
      go.mod
      internal/ports/
        order.go                   # sample interface
      usecases/
        place_order.go
      test/scenarios/
        place_order_test.yaml

  genmock.yaml                     # optional project-level config
  scripts/
    ci-gen.sh                      # runs genmock and checks for diffs in CI
```

---

## 7. Phased Implementation Plan

Each phase is self-contained. It must compile, pass its own tests, and not break the previous phase before moving to the next.

---

### Phase 1 — CLI Shell & Interface Loader

**Goal:** Build a `cmd/genmock` binary that can load Go packages, find all interfaces in them, and print what it found. No code generation yet.

**Deliverables:**

- `cmd/genmock/main.go` — CLI with flag parsing
- `internal/genmock/config.go` — flag and config structs
- `internal/genmock/loader.go` — loads packages using `golang.org/x/tools/go/packages`
- `internal/genmock/analyze.go` — walks loaded packages, finds `types.Interface` types, extracts method names and signatures
- `examples/mockapp/` — minimal Go module with 2-3 sample interfaces to test against

**CLI flags for this phase:**

```
genmock -packages ./internal/...       # glob of packages to scan
genmock -packages ./internal/... -dry-run  # print found interfaces, don't generate
```

**What `-dry-run` prints:**

```
Found interface: github.com/org/app/internal/domain/ports/user.UserRepo
  Methods:
    GetUser(ctx context.Context, id string) (*entity.User, error)
    SaveUser(ctx context.Context, u *entity.User) error

Found interface: github.com/org/app/internal/domain/ports/payment.Gateway
  Methods:
    Charge(ctx context.Context, req *ChargeRequest) (*ChargeResponse, error)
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

`patterns` are the `-packages` flag values, e.g. `"./internal/domain/ports/..."`.

For each loaded package, iterate `pkg.Types.Scope().Names()`, look up each name in the scope, and check if its underlying type is `*types.Interface`. Collect all methods using `iface.NumMethods()` and `iface.Method(i)`.

> **Note:** The analyzer only detects types declared as `type X interface { ... }`. Structs that happen to have methods are not interfaces in Go's type system and will not be found. This is intentional — genmock only mocks interfaces.

**Implementation notes for `analyze.go`:**

Define these types to represent extracted data:

```go
type InterfaceInfo struct {
    PackagePath     string   // e.g. "github.com/org/app/internal/domain/ports/user"
    PackageName     string   // e.g. "user"
    PackageDir      string   // filesystem path to the package directory
    Name            string   // e.g. "UserRepo"
    Methods         []MethodInfo
    HasUnexported   bool     // true if any method uses unexported types — determines mock mode
}

type MethodInfo struct {
    Name       string       // e.g. "GetUser"
    Params     []ParamInfo  // ordered list of parameters
    Results    []ParamInfo  // ordered list of return values
    Signature  string       // full rendered signature for code generation
}

type ParamInfo struct {
    Name     string  // e.g. "ctx", "id" (may be empty for unnamed)
    TypeExpr string  // e.g. "context.Context", "*entity.User", "error"
}
```

The `HasUnexported` field drives the mock mode decision in Phase 2. Set it to `true` whenever any `TypeExpr` in any method refers to a type not visible outside the package (starts with a lowercase letter, or is a type alias to one).

**Phase 1 test scenarios:**

Write Go tests (not YAML — the YAML runner doesn't exist yet) in `internal/genmock/analyze_test.go`:

```
TestLoadPackages_FindsInterfaces      — load examples/mockapp, assert ≥1 interface found
TestLoadPackages_ExtractsMethods      — assert method names and param counts are correct
TestLoadPackages_HandlesUnexportedTypes — interface using unexported type sets HasUnexported=true
TestLoadPackages_EmptyPackage         — package with no interfaces returns empty list, no error
TestLoadPackages_InvalidPattern       — bad package pattern returns descriptive error
```

---

### Phase 2 — Mock Code Generator

**Goal:** Generate `gen_mocks.go` for each found interface. The generated file must compile. No fixture wiring yet.

This phase implements both mock modes described in Section 3.6. The generator inspects `InterfaceInfo.HasUnexported` to decide which template to use.

**Deliverables:**

- `internal/genmock/templates/mock.tmpl` — Go template for typed mock (default for unexported-type interfaces)
- `internal/genmock/templates/universal_mock.tmpl` — Go template for the universal mock
- `internal/genmock/writer.go` — renders template, runs `goimports`, writes file
- Updates to `cmd/genmock/main.go` to actually write files

**Typed mock — what `gen_mocks.go` contains for each interface:**

For each interface `FooBar` in package `pkg`:

1. A struct `FooBarMock` with:
   - `t *testing.T`
   - `mu sync.RWMutex`
   - One `func` field per method: `GetUserFn func(ctx context.Context, id string) (*entity.User, error)`
   - One call-recording slice per method: `GetUserCalls []FooBarMock_GetUser_Call`

2. A call record struct per method:
   ```go
   type FooBarMock_GetUser_Call struct {
       Ctx context.Context
       ID  string
   }
   ```
   (Only input params, not return values.)

3. A constructor `NewFooBarMock(t *testing.T) *FooBarMock`

4. Interface method implementations that record the call and delegate to the `Fn` field (calling `t.Fatalf` if not set).

5. For each method, two helper setters:
   - `SetGetUserFn(fn func(...) (...))` — sets the full function
   - `SetGetUserReturn(u *entity.User, err error)` — sets a fixed-return function (only generated when return types are concrete, not func types)

**Universal mock — what it looks like:**

```go
// UniversalMock is a runtime-dispatched mock that stores handlers by method name.
// It is generated when all interface types are exported and --typed is not set.
type UniversalMock struct {
    t        *testing.T  // optional: nil is allowed for YAML-only use
    mu       sync.RWMutex
    handlers map[string]interface{}   // method name → handler func or fixed-return slice
    calls    map[string][]interface{} // method name → list of call arg slices
}

func NewUniversalMock(t *testing.T) *UniversalMock {
    return &UniversalMock{
        t:        t,
        handlers: make(map[string]interface{}),
        calls:    make(map[string][]interface{}),
    }
}

// SetReturn configures the mock to return fixed values for a named method.
// values must match the method's return signature or the test will panic at runtime.
func (m *UniversalMock) SetReturn(method string, values ...interface{}) {
    m.mu.Lock()
    defer m.mu.Unlock()
    m.handlers[method] = values
}

// SetHandler configures the mock with a full handler function for a named method.
func (m *UniversalMock) SetHandler(method string, fn interface{}) {
    m.mu.Lock()
    defer m.mu.Unlock()
    m.handlers[method] = fn
}

// call is used internally by generated method stubs to dispatch.
func (m *UniversalMock) call(method string, args ...interface{}) []interface{} {
    m.mu.Lock()
    m.calls[method] = append(m.calls[method], args)
    handler, ok := m.handlers[method]
    m.mu.Unlock()

    if !ok {
        if m.t != nil {
            m.t.Fatalf("UniversalMock.%s called but no handler is set.\n"+
                "Set it with: mock.SetReturn(%q, val, err)", method, method)
        }
        panic(fmt.Sprintf("UniversalMock.%s: no handler set", method))
    }
    // If handler is a []interface{} (fixed return), return it directly.
    if vals, ok := handler.([]interface{}); ok {
        return vals
    }
    // Otherwise it's a func — reflect-call it.
    fn := reflect.ValueOf(handler)
    in := make([]reflect.Value, len(args))
    for i, a := range args {
        in[i] = reflect.ValueOf(a)
    }
    out := fn.Call(in)
    result := make([]interface{}, len(out))
    for i, v := range out {
        result[i] = v.Interface()
    }
    return result
}
```

Each method on the interface also gets a generated typed stub that calls `m.call(...)` and unpacks the return values with a type assertion:

```go
// Generated stub for UserRepo.GetUser on the universal mock
func (m *UniversalMock) GetUser(ctx context.Context, id string) (*entity.User, error) {
    out := m.call("GetUser", ctx, id)
    var u *entity.User
    if out[0] != nil {
        u = out[0].(*entity.User) // runtime type assertion — panics if wrong type
    }
    var err error
    if out[1] != nil {
        err = out[1].(error)
    }
    return u, err
}
```

> **For junior engineers:** The type assertion `out[0].(*entity.User)` will panic at runtime if the fixture returns the wrong type. This is the tradeoff of quick mode — you get faster setup, but errors are caught later. Typed mode avoids this by making the wrong type a compile error.

**Mode selection in the generator:**

```go
// In writer.go
func selectTemplate(info InterfaceInfo, cfg Config) string {
    if info.HasUnexported || cfg.ForceTyped {
        return "templates/mock.tmpl"         // typed mock
    }
    return "templates/universal_mock.tmpl"   // universal mock
}
```

**Template strategy:**

Use `text/template` (not `html/template`). Store templates in `internal/genmock/templates/` and embed them with `//go:embed`. After rendering, pipe through `golang.org/x/tools/imports` (goimports) to auto-resolve imports.

The template must correctly handle:
- Variadic parameters (`...string` → emit `args ...string`)
- Multiple return values
- The `error` type (always last, needs no name)
- `context.Context` (first param by convention, not enforced)
- Import deduplication via goimports

**Writer behavior:**

- Default output path: `<pkgDir>/mocks/gen_mocks.go`
- If the `mocks/` directory does not exist, create it.
- If `gen_mocks.go` already exists, overwrite it (it's generated).
- Always write the header comment: `// Code generated by genmock — DO NOT EDIT.`

**Phase 2 test scenarios:**

```
TestGenerate_TypedMock_ProducesCompilingCode
  — run genmock on an interface with unexported types
  — compile the output with os/exec go build
  — assert no compilation errors

TestGenerate_UniversalMock_ProducesCompilingCode
  — run genmock on an interface with all exported types (no --typed flag)
  — compile the output
  — assert no compilation errors

TestGenerate_AutoDetect_UnexportedForcesTyped
  — interface with one unexported param type
  — assert HasUnexported=true and typed template is selected

TestGenerate_MockImplementsInterface
  — var _ ports.OrderRepo = (*OrderRepoMock)(nil)  (compile-time check)

TestGenerate_UniversalMock_WrongType_PanicsAtRuntime
  — set a handler returning a string where *entity.User is expected
  — call the method
  — assert panic occurs (recover and check message)

TestGenerate_TypedMock_PanicsWhenFnNotSet
  — instantiate typed mock without setting any Fn
  — call a method on it
  — assert t.Fatalf was called

TestGenerate_SetterSetsReturn
TestGenerate_CallsRecorded
TestGenerate_Idempotent
```

---

### Phase 3 — Fixture Registry & Constructor Pattern

**Goal:** Define the fixture registry pattern and implement `test/fixtures/` for the `examples/mockapp` sample app. No YAML loading yet.

**Deliverables:**

- `test/fixtures/registry.go` — central registry and resolver function
- `test/fixtures/users.go` (and equivalent for mockapp entities) — constructors, clone helpers, named registry
- Documentation of the pattern (inline comments are sufficient)

**Registry design:**

```go
// test/fixtures/registry.go
package fixtures

import "fmt"

// RegistryEntry holds a factory function for a fixture.
// The factory returns interface{} so the central registry can hold any type.
type RegistryEntry struct {
    // Factory returns a fresh instance of the fixture.
    // It must never return the same pointer twice.
    Factory func() interface{}
}

// GlobalRegistry maps "registryName.fixtureName" to a RegistryEntry.
var GlobalRegistry = map[string]RegistryEntry{}

// Register adds a set of typed factories under a given registry name prefix.
// Example: Register("users", map[string]func() interface{}{"validUserA": ...})
func Register(name string, entries map[string]func() interface{}) {
    for k, v := range entries {
        GlobalRegistry[name+"."+k] = RegistryEntry{Factory: v}
    }
}

// Resolve looks up a fixture by its "registry.name" reference and calls the factory.
// Returns an error if the reference is not found.
func Resolve(ref string) (interface{}, error) {
    entry, ok := GlobalRegistry[ref]
    if !ok {
        return nil, fmt.Errorf("fixture %q not found in registry — did you register it?", ref)
    }
    return entry.Factory(), nil
}
```

**Per-entity fixture file:**

```go
// test/fixtures/users.go
package fixtures

import (
    "github.com/yourorg/app/internal/entity"
)

func init() {
    Register("users", map[string]func() interface{}{
        "validUserA": func() interface{} { return NewValidUserA() },
        "adminUser":  func() interface{} { return NewAdminUser() },
    })
}

func NewValidUserA() *entity.User {
    return &entity.User{ID: "user-123", Name: "Alice", Role: "member", Active: true}
}

func NewAdminUser() *entity.User {
    return &entity.User{ID: "admin-001", Name: "Bob", Role: "admin", Active: true}
}

func CloneUser(u *entity.User) *entity.User {
    c := *u
    return &c
}
```

Note: `init()` is used to self-register at package load time. The test file just needs to `import _ "github.com/yourorg/app/test/fixtures"` to trigger registration.

**Typed resolver helpers:**

Each fixture file should also provide a typed resolver to avoid the `interface{}` cast in `ApplyFixtures`:

```go
// ResolveUser looks up a fixture by ref and type-asserts it to *entity.User.
func ResolveUser(ref string) (*entity.User, error) {
    v, err := Resolve(ref)
    if err != nil {
        return nil, err
    }
    u, ok := v.(*entity.User)
    if !ok {
        return nil, fmt.Errorf("fixture %q is not *entity.User (got %T)", ref, v)
    }
    return u, nil
}
```

**Phase 3 test scenarios:**

```
TestRegistry_Resolve_ReturnsCorrectType
  — Resolve("users.validUserA") returns *entity.User, no error

TestRegistry_Resolve_FreshInstanceEachTime
  — call Resolve("users.validUserA") twice
  — assert the two returned pointers are different addresses

TestRegistry_Resolve_UnknownRef_ReturnsDescriptiveError
  — Resolve("users.doesNotExist") returns error containing "not found in registry"

TestRegistry_ResolveUser_WrongType_ReturnsDescriptiveError
  — register a fixture under users.badType that returns a string
  — call ResolveUser("users.badType")
  — assert error contains the actual type name

TestCloneUser_IsIndependent
  — clone a user, mutate the clone, assert original is unchanged
```

---

### Phase 4 — YAML Scenario Runner

**Goal:** Build `internal/testrunner` — the library that loads YAML scenario files, runs each scenario as a subtest, and provides assertion helpers. This is the core runtime of the whole system.

**Deliverables:**

- `internal/testrunner/runner.go` — `RunScenarios`, `LoadScenarios`, `Scenario` type
- `internal/testrunner/assert.go` — `Assert`, full equality and partial field matching

**Scenario struct (Go representation of one YAML scenario):**

```go
// internal/testrunner/runner.go
package testrunner

import "encoding/json"

type Scenario struct {
    Name               string                 `yaml:"name"`
    Input              map[string]interface{} `yaml:"input"`
    Fixtures           map[string]string      `yaml:"fixtures"`
    ExpectOutput       map[string]interface{} `yaml:"expect_output"`
    ExpectOutputFields map[string]interface{} `yaml:"expect_output_fields"`
    ExpectError        *ErrorExpectation      `yaml:"expect_error"`
}

type ErrorExpectation struct {
    Type            string `yaml:"type"`             // e.g. "*myerrors.NotFound"
    MessageContains string `yaml:"message_contains"` // substring match
}
```

**Validation rules (enforced at load time):**

- `name` is required and must be non-empty.
- `expect_output` and `expect_output_fields` are mutually exclusive — both present is an error.
- `expect_error` and `expect_output` are mutually exclusive.
- `expect_error` and `expect_output_fields` are mutually exclusive.
- A scenario with none of the three expect fields is allowed (useful for smoke tests, but emits a warning to `t.Log`).

**`UnmarshalInput` helper:**

```go
// UnmarshalInput decodes the scenario's input map into a typed struct.
// target must be a pointer to a struct.
// It marshals Input to JSON then unmarshals into target (YAML → JSON → struct).
func (s *Scenario) UnmarshalInput(t *testing.T, target interface{}) {
    t.Helper()
    b, err := json.Marshal(s.Input)
    if err != nil {
        t.Fatalf("scenario %q: failed to marshal input: %v", s.Name, err)
    }
    if err := json.Unmarshal(b, target); err != nil {
        t.Fatalf("scenario %q: failed to unmarshal input into %T: %v", s.Name, target, err)
    }
}
```

**`Assert` helper:**

```go
// Assert checks the result of a use-case execution against the scenario's expectations.
// output should be the value returned by the use-case (can be nil if error path).
// err should be the error returned by the use-case (can be nil if success path).
func (s *Scenario) Assert(t *testing.T, output interface{}, err error) {
    t.Helper()

    if s.ExpectError != nil {
        assertError(t, s.Name, s.ExpectError, err)
        return
    }

    if err != nil {
        t.Fatalf("scenario %q: unexpected error: %v", s.Name, err)
    }

    if s.ExpectOutput != nil {
        assertFullEqual(t, s.Name, s.ExpectOutput, output)
        return
    }

    if s.ExpectOutputFields != nil {
        assertPartialFields(t, s.Name, s.ExpectOutputFields, output)
        return
    }
}
```

**Full equality (`assertFullEqual`):**

Marshal output to JSON, unmarshal to `map[string]interface{}`, compare with `reflect.DeepEqual` against `ExpectOutput`. If they differ, print a readable diff using `go-cmp` or manually print expected vs actual.

**Partial field matching (`assertPartialFields`):**

`ExpectOutputFields` keys are dot-notation paths like `"user.id"` or `"roles[0]"`. Marshal output to JSON, unmarshal to a generic map, then traverse the path to get the value. Compare to expected. A missing path is a test failure with a clear error.

Example:
```go
// path "user.roles[0]" on {"user": {"roles": ["admin", "member"]}}
// → traverse: map["user"] → map["roles"] → array[0] → "admin"
```

Implement a small `getByPath(obj interface{}, path string) (interface{}, error)` helper that splits on `.` and `[n]`.

**`RunScenarios` function:**

```go
// RunScenarios loads all scenarios from yamlPath and runs each as a t.Run subtest.
// The execute callback is called once per scenario. It receives the scenario
// so it can call sc.UnmarshalInput and sc.Assert.
func RunScenarios(t *testing.T, yamlPath string, execute func(t *testing.T, sc Scenario)) {
    t.Helper()
    scenarios, err := LoadScenarios(yamlPath)
    if err != nil {
        t.Fatalf("RunScenarios: failed to load %q: %v", yamlPath, err)
    }
    if len(scenarios) == 0 {
        t.Logf("WARNING: no scenarios found in %q", yamlPath)
    }
    for _, sc := range scenarios {
        sc := sc // capture for closure
        t.Run(sc.Name, func(t *testing.T) {
            execute(t, sc)
        })
    }
}
```

**Phase 4 test scenarios:**

These are Go tests in `internal/testrunner/runner_test.go`:

```
TestLoadScenarios_ParsesValidYAML
  — load a test YAML file with 3 scenarios
  — assert all 3 are loaded with correct names and fixture maps

TestLoadScenarios_MutualExclusivity_ExpectOutputAndFields
  — YAML with both expect_output and expect_output_fields
  — assert LoadScenarios returns error

TestLoadScenarios_MissingName
  — YAML scenario with empty name
  — assert LoadScenarios returns error

TestScenario_UnmarshalInput_TypedStruct
  — scenario with input: {user_id: "abc", count: 3}
  — UnmarshalInput into struct{UserID string `json:"user_id"`; Count int `json:"count"`}
  — assert fields populated correctly

TestAssert_FullEquality_Pass
TestAssert_FullEquality_Fail_PrintsDiff

TestAssert_PartialFields_Pass
TestAssert_PartialFields_NestedPath
TestAssert_PartialFields_ArrayIndex
TestAssert_PartialFields_MissingPath_Fails

TestAssert_ErrorExpectation_MessageContains_Pass
TestAssert_ErrorExpectation_UnexpectedNilError_Fails
TestAssert_ErrorExpectation_WrongMessage_Fails

TestRunScenarios_RunsEachAsSubtest
  — verify t.Run is called once per scenario
```

---

### Phase 5 — ApplyFixtures Code Generator

**Goal:** Extend `genmock` to also generate `apply_fixtures.go` — the bridge between YAML fixture references and typed mock setters. After this phase, the full end-to-end flow from YAML to test execution works.

**Deliverables:**

- `internal/genmock/templates/apply_fixtures.tmpl`
- Updates to `analyze.go` to determine which fixture type each method return value corresponds to
- Updates to `writer.go` to emit apply_fixtures.go alongside gen_mocks.go
- End-to-end test in `examples/mockapp`

**What apply_fixtures.go does:**

For each interface method that returns a domain entity (i.e. not just `error`), generate a case in a switch statement:

```go
case "UserRepo.GetUser":
    u, err := fixtures.ResolveUser(ref)
    if err != nil {
        return fmt.Errorf("ApplyFixtures: %w", err)
    }
    mock.SetGetUserReturn(u, nil)
```

**How the generator knows which resolver to call:**

The generator needs a mapping from return type to resolver function name. This is done via configuration in `genmock.yaml`:

```yaml
# genmock.yaml
fixture_type_map:
  "*entity.User":    "fixtures.ResolveUser"
  "*entity.Payment": "fixtures.ResolvePayment"
  "*entity.Order":   "fixtures.ResolveOrder"
```

If a return type is not in `fixture_type_map`, the generator emits a comment placeholder:

```go
case "UserRepo.SomeUnmappedMethod":
    // TODO: add "*entity.SomeType" to fixture_type_map in genmock.yaml
    return fmt.Errorf("ApplyFixtures: no fixture resolver configured for UserRepo.SomeUnmappedMethod")
```

**Phase 5 test scenarios:**

```
TestApplyFixtures_WiresCorrectMock
  — load scenario with fixtures: {UserRepo.GetUser: "users.validUserA"}
  — call ApplyFixtures on a fresh UserRepoMock
  — call mock.GetUser(...)
  — assert it returns validUserA's fields

TestApplyFixtures_UnknownKey_ReturnsDescriptiveError
  — fixtures map has key "UserRepo.NoSuchMethod"
  — assert error contains "unknown fixture key"

TestApplyFixtures_UnknownFixtureRef_ReturnsDescriptiveError
  — fixtures map has "UserRepo.GetUser": "users.doesNotExist"
  — assert error contains "not found in registry"

TestEndToEnd_YAMLToTestResult
  — load examples/mockapp scenario YAML
  — run RunScenarios against the mockapp use-case
  — assert all scenarios pass
```

---

### Phase 6 — Call Recording & Assertion

**Goal:** Add helpers to the generated mock so tests can assert that methods were called (or not called), how many times, and with what arguments. This is the second half of what mocks are for.

**Deliverables:**

- Update `mock.tmpl` to include call recording (already sketched in Phase 2 — finalize here)
- Add `AssertCalled`, `AssertNotCalled`, `AssertCalledWith`, `AssertCalledTimes` methods to each generated mock
- Add YAML support for `expect_calls` in scenarios

**Generated assertion methods:**

```go
// AssertCalledTimes asserts that GetUser was called exactly n times.
func (m *UserRepoMock) AssertGetUserCalledTimes(t *testing.T, n int) {
    t.Helper()
    m.mu.RLock()
    got := len(m.GetUserCalls)
    m.mu.RUnlock()
    if got != n {
        t.Errorf("UserRepoMock.GetUser: expected %d calls, got %d", n, got)
    }
}

// AssertGetUserNotCalled asserts the method was never called.
func (m *UserRepoMock) AssertGetUserNotCalled(t *testing.T) {
    t.Helper()
    m.AssertGetUserCalledTimes(t, 0)
}

// AssertGetUserCalledWith asserts the most recent call had these arguments.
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

**YAML `expect_calls` extension:**

```yaml
- name: "Save is called exactly once"
  input:
    user_id: "user-123"
  fixtures:
    UserRepo.GetUser: "users.validUserA"
    UserRepo.SaveUser: "noop"
  expect_calls:
    UserRepo.SaveUser: 1
    UserRepo.GetUser: 1
  expect_output:
    id: "user-123"
```

The `expect_calls` map is an addition to `Scenario` struct. The testrunner resolves it after the use-case executes by calling the appropriate `AssertXCalledTimes` method via the generated `AssertCalls` helper.

**Generated `AssertCalls` helper (in apply_fixtures.go):**

```go
// AssertCalls checks that each method in callExpectations was called the specified number of times.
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

**Phase 6 test scenarios:**

```
TestCallRecording_RecordsArgs
TestCallRecording_ThreadSafe  (run 10 goroutines calling mock concurrently)
TestAssertCalledTimes_Pass
TestAssertCalledTimes_Fail_PrintsCount
TestAssertCalledWith_Pass
TestAssertCalledWith_FailsWhenNeverCalled
TestYAML_ExpectCalls_Pass
TestYAML_ExpectCalls_FailsWhenCountWrong
```

---

### Phase 7 — gofakeit Integration & Random Fixtures

**Goal:** Allow fixtures to produce randomized but realistic data, gated behind a build tag so it doesn't affect production test builds.

**Deliverables:**

- `test/fixtures/fake_users.go` (build tag: `faketest`)
- `test/fixtures/fake_registry.go` (registers `random.*` fixtures)
- Documentation on seeded vs random usage

**Build tag pattern:**

```go
//go:build faketest

package fixtures

import (
    "github.com/brianvoe/gofakeit/v6"
    "github.com/yourorg/app/internal/entity"
)

// FakeUser returns a randomly populated User using gofakeit.
// Seed with fixtures.SetFakeSeed(42) for determinism.
func FakeUser() *entity.User {
    return &entity.User{
        ID:     gofakeit.UUID(),
        Name:   gofakeit.Name(),
        Email:  gofakeit.Email(),
        Role:   "member",
        Active: true,
    }
}

func init() {
    Register("random", map[string]func() interface{}{
        "user": func() interface{} { return FakeUser() },
    })
}
```

**Seed helper:**

```go
// SetFakeSeed seeds gofakeit for deterministic random fixtures.
// Call this in TestMain: fixtures.SetFakeSeed(42)
func SetFakeSeed(seed int64) {
    gofakeit.Seed(seed)
}
```

**Usage in YAML:**

```yaml
- name: "Stress — random user input"
  input:
    user_id: "random-id"
  fixtures:
    UserRepo.GetUser: "random.user"
  expect_output_fields:
    active: true   # only assert the field we care about
```

**Caveats to document:**

Adding fields to a struct changes which values `gofakeit` assigns to subsequent fields if you rely on field order. Always seed AND document what field-level assumptions your scenario makes. Prefer `expect_output_fields` over `expect_output` for random fixtures.

**Phase 7 test scenarios:**

```
TestFakeUser_BuildTagGated  (compile without faketest tag, assert FakeUser undefined)
TestFakeUser_ReturnsNonNil
TestFakeUser_WithSeed_Deterministic  (same seed → same name)
TestFakeUser_WithoutSeed_DifferentEachTime
TestRegistry_RandomFixture_Resolves
```

---

### Phase 8 — Polish, Config File & CI Integration

**Goal:** Production-ready CLI with config file support, `go:generate` directive injection, CI drift detection, fixture drift checking, and a complete example app.

**Deliverables:**

- `genmock.yaml` config file support
- `--insert-go-generate` flag
- `--check-fixtures` flag for fixture drift detection
- `scripts/ci-gen.sh` — run genmock and `git diff --exit-code` to detect uncommitted generated code
- `examples/mockapp` fully fleshed out with all phases integrated
- `README.md` for the tool

**`genmock.yaml` format:**

```yaml
packages:
  - ./internal/domain/ports/...

output_template: "{{.PkgDir}}/mocks/gen_mocks.go"

fixture_type_map:
  "*entity.User":    "fixtures.ResolveUser"
  "*entity.Payment": "fixtures.ResolvePayment"

exclude_interfaces:
  - "InternalHelper"

insert_go_generate: true

# Force typed mocks for all interfaces, even if all types are exported.
# Default: false (auto-detect based on whether unexported types are present)
force_typed: false
```

**Config loading precedence (highest to lowest):**
1. CLI flags
2. `genmock.yaml` in current directory
3. Built-in defaults

**`--insert-go-generate` behavior:**

When enabled, add this comment to each source file that contains an interface that was mocked:

```go
//go:generate go run github.com/yourorg/app/cmd/genmock -packages .
```

Only add if not already present. Do not add to generated files.

**`--check-fixtures` behavior:**

This flag scans all YAML scenario files and the fixture registry, then prints a report of mismatches — fixture references in YAML that don't exist in the registry, and registered fixtures that are never referenced anywhere. It does not modify any files.

```
$ genmock --check-fixtures

Fixture drift report:
  MISSING (in YAML but not in registry):
    users.suspendedUser  — referenced in test/scenarios/user_service/get_user_test.yaml:14

  UNUSED (in registry but never referenced in any YAML):
    payments.expiredCard — registered in test/fixtures/payments.go

  OK: 12 fixture references are valid.
```

Run this in CI as a separate step from the generator itself. It does not fail on unused fixtures by default (use `--check-fixtures-strict` to treat unused as an error).

**CI script:**

```bash
#!/usr/bin/env bash
# scripts/ci-gen.sh
set -euo pipefail

echo "Running genmock..."
go run ./cmd/genmock

echo "Checking for uncommitted generated file changes..."
if ! git diff --exit-code -- '*/mocks/gen_mocks.go' '*/mocks/apply_fixtures.go'; then
    echo ""
    echo "ERROR: Generated files are out of date."
    echo "Run 'go generate ./...' locally and commit the updated files."
    exit 1
fi

echo "Checking fixture drift..."
go run ./cmd/genmock --check-fixtures

echo "OK — generated files are up to date."
```

**`examples/mockapp` requirements:**

The mockapp must:
- Have at least 2 interfaces — one with all exported types (universal mock), one with an unexported type (typed mock)
- Have at least 5 YAML scenarios covering: happy path, error path, partial match, call count assertion, random fixture
- Have a `TestMain` that calls `fixtures.SetFakeSeed(42)`
- Be runnable with `go test ./...` from within `examples/mockapp/`
- Be run in CI as part of the generator's own test suite

**Phase 8 test scenarios:**

```
TestConfigFile_LoadsDefaults
TestConfigFile_CLIFlagsOverrideFile
TestConfigFile_ForceTyped_OverridesAutoDetect
TestInsertGoGenerate_AddsComment
TestInsertGoGenerate_Idempotent  (running twice doesn't add it twice)
TestCheckFixtures_ReportsMissingRef
TestCheckFixtures_ReportsUnusedFixture
TestCheckFixtures_Strict_FailsOnUnused
TestCIScript_DetectsDrift  (integration: modify a generated file, run ci-gen.sh, assert exit 1)
TestMockApp_AllScenariosPass  (runs go test in examples/mockapp)
TestMockApp_UnexportedTypeInterface_Compiles  (typed mock)
TestMockApp_ExportedOnlyInterface_UsesUniversalMock  (universal mock)
```

---

## 8. YAML Scenario Schema Reference

```yaml
# Full schema with all optional fields shown
- name: "Human-readable scenario name"           # REQUIRED

  input:                                          # REQUIRED (can be empty map {})
    field_name: value                             # any key-value pairs
    nested:
      key: value

  fixtures:                                       # OPTIONAL
    "InterfaceName.MethodName": "registry.fixtureName"
    # Examples:
    # "UserRepo.GetUser": "users.validUserA"
    # "PaymentGateway.Charge": "payments.cardDeclined"

  # Choose ONE of the three expect blocks:

  expect_output:                                  # Full deep-equal match
    field: value
    nested:
      field: value

  expect_output_fields:                           # Partial match — only listed fields checked
    "field": value
    "nested.field": value
    "array[0]": value

  expect_error:                                   # Assert an error was returned
    type: "*mypackage.NotFoundError"              # OPTIONAL: Go type name of the error
    message_contains: "not found"                 # OPTIONAL: substring match on err.Error()

  expect_calls:                                   # OPTIONAL: assert method call counts
    "InterfaceName.MethodName": 1                 # exact call count expected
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
| ✓ | ✓ | ✓ | ✗ ERROR |

---

## 9. Generated Code Reference

### gen_mocks.go

| Element | Description |
|---------|-------------|
| `type XxxMock struct` | One per interface. Contains `t`, `mu`, `FooFn` fields, `FooCalls` slices. |
| `type XxxMock_Foo_Call struct` | One per method. Contains one field per input parameter. |
| `func NewXxxMock(t) *XxxMock` | Constructor. Always use this, never `&XxxMock{}`. |
| `func (m) Foo(args) returns` | Interface implementation. Records call, delegates to FooFn. |
| `func (m) SetFooFn(fn)` | Sets the full function. For dynamic behavior. |
| `func (m) SetFooReturn(vals...)` | Sets a fixed-return wrapper. For simple cases. |
| `func (m) AssertFooCalledTimes(t, n)` | Asserts exact call count. |
| `func (m) AssertFooNotCalled(t)` | Asserts zero calls. |
| `func (m) AssertFooCalledWith(t, args...)` | Asserts most recent call args. |

### universal_mock (gen_mocks.go, quick mode)

| Element | Description |
|---------|-------------|
| `type UniversalMock struct` | One per package. Runtime-dispatched via `map[string]interface{}`. |
| `func NewUniversalMock(t) *UniversalMock` | Constructor. Pass `nil` for `t` in YAML-only usage. |
| `func (m) SetReturn(method, vals...)` | Sets fixed return values for a method by name. |
| `func (m) SetHandler(method, fn)` | Sets a full handler func for a method by name. |
| `func (m) Foo(args) returns` | Generated typed stub — calls `m.call("Foo", ...)` and type-asserts results. |
| `func (m) AssertCalledTimes(t, method, n)` | Asserts call count for any method by name. |

### apply_fixtures.go

| Element | Description |
|---------|-------------|
| `func ApplyFixtures(t, mock, fixtureMap)` | Wires YAML fixture references to mock setters. |
| `func AssertCalls(t, mock, callExpectations)` | Checks call count expectations from YAML. |

---

## 10. Design Decisions & Rationale

**Why in-package generation?**
Go's visibility rules require that a mock implementing an interface with unexported types must live in the same package as those types. See Section 3.2 for the full explanation.

**Why two mock modes (typed and universal)?**
Typed mocks give compile-time safety at the cost of more generated code and slightly more verbose setup. Universal mocks enable the fastest YAML-first onboarding with zero boilerplate — but type mismatches are only caught at runtime. Auto-detect picks the right mode per-interface: interfaces with unexported types always get typed mocks because universal mocks simply can't compile in that case. See Section 3.6 for the full decision tree.

**Why function fields instead of `testify/mock`?**
Function fields give compile-time type safety. You cannot accidentally pass the wrong type because the assignment will fail to compile. `testify/mock`'s `On("method", args...).Return(vals...)` is entirely runtime-checked; typos in method names are silent until the test panics.

**Why YAML and not Go structs for scenarios?**
YAML scenarios can be written by non-Go developers (QA, product), generated by AI agents without needing to compile code, and diff'd cleanly in code review. A test written in Go is harder for an AI agent to author because it requires understanding imports, types, and compilation.

**Why `init()` for fixture registration?**
The `init()` pattern means fixture files self-register when imported. The test file only needs a blank import (`import _ "test/fixtures"`) or a direct import for the typed resolvers. This avoids a central registration call that would need to be updated every time a fixture file is added.

**Why `gofakeit` behind a build tag?**
`gofakeit` is a test dependency. It should never appear in production binaries. The build tag ensures it is only compiled in when explicitly opted in, and the main `go test ./...` run never pulls it in.

**Why not commit generated files?**
Generated files create merge conflicts and churn in PRs. The CI script catches drift. Developers run `go generate` locally. Exception: if your CI doesn't support it, committing is acceptable as a fallback — the files are idempotent.

**Why `--check-fixtures` instead of runtime errors?**
Fixture drift (YAML referencing a fixture that was renamed or deleted) is currently only caught at test runtime. The `--check-fixtures` flag surfaces this earlier, in CI, before tests run. It's faster feedback at lower cost.

---

## 11. Known Constraints & Non-Goals

**Constraints:**

- Interfaces using generic type parameters (e.g. `Repo[T any]`) are not supported in Phase 1-5. Add generics support as a stretch goal after Phase 8 is stable.
- Interfaces with more than one return value that is a domain entity (e.g. `GetUserAndProfile() (*User, *Profile, error)`) require a custom `ApplyFixtures` case. The generator will emit a `TODO` comment. The developer must fill it in manually.
- The YAML `expect_error.type` field does Go type-name matching as a string comparison. It does not use reflection to verify the error implements the type at the binary level. This is a known limitation — it's a convenience check, not a guarantee.
- Universal mocks use `reflect` for handler dispatch, which means type mismatches are caught at runtime, not compile time. For stricter teams or larger codebases, use `--typed` or rely on the auto-detect rule for unexported types.

**Non-Goals (explicitly out of scope for all phases):**

- Mocking interfaces from third-party packages directly (define your own wrapper interfaces and mock those)
- HTTP/gRPC level integration testing
- Test parallelism management (beyond thread-safe call recording)
- IDE plugin or LSP integration
- Automatic fixture generation from struct definitions (you always write fixtures by hand)
- Replacing `go test` — this tool always runs inside standard `go test`

