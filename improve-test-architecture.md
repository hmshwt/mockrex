# Spec: Migrate Integration Test App to `testdata/` Nested Module

**Audience:** Junior engineer  
**Project:** `universalmocker` / `mockrex`  
**Status:** Ready to implement

---

## Problem Statement

The current setup has a chicken-and-egg problem:

1. `examples/mockapp/` is the source of truth for the test app, but it contains `.disabled` test files because the generated code doesn't exist yet — so it can't compile as-is.
2. The real runnable app lives in `temp/mockapp-test/`, which is ephemeral (gitignored, wiped by `clean`), built by `just test-setup`.
3. Running `go test ./...` from the root tries to compile everything including `examples/mockapp`, which has import paths and missing generated files — causing errors.
4. The `temp/` approach means CI always rebuilds state from scratch, the test app is never version-controlled in a runnable form, and the `just` glue is load-bearing.

**Goal:** Replace this with a self-contained `testdata/mockapp/` that has its own `go.mod`, is always compilable, is fully version-controlled, and is invoked cleanly from integration tests — with no disabled files and no fragile copy-step logic.

---

## Proposed Directory Layout

```
universalmocker/
├── cmd/mockrex/
├── internal/
│   ├── mockrex/
│   │   └── testdata/          ← small focused fixtures for unit tests (see Section 6)
│   └── testrunner/
├── testdata/
│   └── mockapp/               ← NEW: replaces examples/mockapp + temp/mockapp-test
│       ├── go.mod             ← own module: "mockapp"
│       ├── go.sum
│       ├── vendor/            ← committed vendor dir (see Section 4)
│       ├── entity/
│       │   ├── errors.go
│       │   ├── order.go
│       │   └── user.go
│       ├── ports/
│       │   ├── typed/
│       │   │   ├── order_repo.go
│       │   │   ├── order_usecase.go
│       │   │   ├── gen_mocks.go       ← committed generated file
│       │   │   ├── apply_fixtures.go  ← committed generated file
│       │   │   └── order_test.go      ← real test, no .disabled
│       │   └── universal/
│       │       ├── user_repo.go
│       │       ├── gen_mocks.go
│       │       └── apply_fixtures.go
│       ├── test/
│       │   ├── builders/
│       │   │   ├── gen_builders.go
│       │   │   ├── builders_test.go   ← real test, no .disabled
│       │   │   └── fixtures_test.go   ← real test, no .disabled
│       │   ├── scenarios/
│       │   │   └── place_order_test.yaml
│       │   └── fixtures.yaml
│       ├── usecases/
│       └── mockrex.yaml
├── examples/                  ← OPTIONAL: keep as human-readable docs/demo only, no tests
├── go.mod                     ← root module unchanged
└── justfile
```

---

## Step-by-Step Implementation

### Step 1 — Create the nested module

```bash
mkdir -p testdata/mockapp
cd testdata/mockapp
go mod init mockapp
```

The module name `mockapp` is intentionally simple — it's a self-contained test fixture, not a published package. It does **not** need to reference `universalmocker` as a dependency.

---

### Step 2 — Copy and clean up source files

Copy everything from `examples/mockapp/` into `testdata/mockapp/`:

```bash
cp -r examples/mockapp/* testdata/mockapp/
```

Then do the following cleanup:

**Rename all `.disabled` files to their real names:**
```bash
cd testdata/mockapp
mv ports/typed/order_test.go.disabled       ports/typed/order_test.go
mv test/builders/builders_test.go.disabled  test/builders/builders_test.go
mv test/builders/fixtures_test.go.disabled  test/builders/fixtures_test.go
```

These files were disabled because the generated code they depend on didn't exist. In the new setup, the generated files will be committed alongside them (see Step 3), so they can be real `.go` files from day one.

---

### Step 3 — Commit the generated files

This is the key philosophical shift. Previously, generated files (`gen_mocks.go`, `apply_fixtures.go`, `gen_builders.go`) were produced at test-setup time by running `mockrex`. In `testdata/mockapp/` they are **committed to git**.

Why this is correct:
- `testdata/` is a known Go convention for checked-in test fixtures
- The generated files are the *expected output* of your tool — committing them lets you diff them in PRs to see if your tool's output changed
- It makes the module always compilable without any pre-step
- This is exactly how `sqlc`, `protoc`, and similar tools handle their own test fixtures

**Run mockrex once to generate, then commit:**
```bash
cd testdata/mockapp
../../build/mockrex   # or: go run ../../cmd/mockrex
git add .
git commit -m "feat: add testdata/mockapp as nested integration test module"
```

---

### Step 4 — Third-party dependencies and vendoring

When `testdata/mockapp` needs to import real third-party packages (e.g. to test mocking of external interfaces), add them normally to the nested `go.mod`:

```
module mockapp

go 1.22

require (
    github.com/some/thirdparty v1.2.3
)
```

**Always vendor the dependencies:**

```bash
cd testdata/mockapp
go mod tidy
go mod vendor
git add vendor/ go.mod go.sum
git commit -m "chore: vendor testdata/mockapp dependencies"
```

Commit the entire `vendor/` directory. This is the right call here because:

- `testdata/` is already committed fixture data — vendor is just more fixture data
- When integration tests copy the app into `t.TempDir()`, the copy is instantly usable with no network, no `go mod download`, no module cache concerns
- CI works on a clean checkout with zero network dependency for test fixtures
- The exact dependency versions are frozen and visible in git history

**The `go.mod` for a dependency-free app** (minimal case) is simply:

```
module mockapp

go 1.22
```

**The `go.mod` for an app with third-party deps** adds a require block and a vendor directive:

```
module mockapp

go 1.22

require (
    github.com/some/thirdparty v1.2.3
)
```

No replace directives, no reference to `universalmocker`. The test app is not an integration point with the parent module — it's a filesystem fixture that `mockrex` reads and writes.

**Multiple test apps with different dependency profiles** follow the same pattern — each gets its own `go.mod` and its own `vendor/`:

```
testdata/
  mockapp/           ← stdlib only, no vendor needed
  mockapp-thirdparty/← has external deps, has vendor/
  mockapp-minimal/   ← single interface, stdlib only
```

---

### Step 5 — The pristine copy contract and parallel tests

`testdata/mockapp/` is **read-only from the perspective of any test**. Tests never write into it. The pattern is:

```
testdata/mockapp/   ← pristine, committed, never mutated by test runs
      ↓  (copy)
  t.TempDir()       ← test mutates this freely: runs mockrex, inspects output
      ↓  (compare)
testdata/mockapp/   ← golden reference: generated files must match what's committed
```

Concretely in a test:

```go
func TestGeneratorIntegration(t *testing.T) {
    appDir := filepath.Join("..", "..", "testdata", "mockapp")

    // Each test gets its own isolated mutable copy
    tmp := t.TempDir()  // cleaned up automatically after test
    copyDir(t, appDir, tmp)

    err := runMockrex(tmp)
    require.NoError(t, err)

    // Assert output matches the committed golden files
    assertFileMatchesGolden(t, tmp, appDir, "ports/typed/gen_mocks.go")
    assertFileMatchesGolden(t, tmp, appDir, "ports/universal/gen_mocks.go")
    assertFileMatchesGolden(t, tmp, appDir, "test/builders/gen_builders.go")
}
```

Because every test gets its own `t.TempDir()`, parallel execution is free. Add `t.Parallel()` to each integration test and run with `-parallel 8`:

```go
func TestScenarioTyped(t *testing.T) {
    t.Parallel()
    tmp := copyTestApp(t, "testdata/mockapp")
    // ...
}

func TestScenarioUniversal(t *testing.T) {
    t.Parallel()
    tmp := copyTestApp(t, "testdata/mockapp")
    // ...
}
```

No locking, no contention. Each test reads from the same pristine source and mutates its own private copy.

---

### Step 6 — Unit tests for analyze/write components

`internal/mockrex/` contains `analyze.go`, `loader.go`, `writer.go` and their tests. These are **unit tests**, not integration tests. They should be fast and they do not need to run `mockrex` as a subprocess.

**Is it OK to read from `testdata/mockapp` without copying?**

Yes, with one condition: the test must be **read-only**. If your `analyze_test.go` or `loader_test.go` calls `packages.Load()` pointing at `testdata/mockapp` to parse its interfaces and types, that is perfectly fine — it never writes anything, the pristine copy stays pristine.

```go
// This is fine — read-only use of the pristine testdata app
func TestAnalyzeInterfaces(t *testing.T) {
    appDir := filepath.Join("..", "..", "testdata", "mockapp")
    result, err := Analyze(appDir)
    require.NoError(t, err)
    assert.Len(t, result.Interfaces, 3)
}
```

The pristine copy contract is only violated if you call a writer/generator on the path directly. As long as you're only loading and analyzing, no copy is needed.

**However — this is almost certainly why your tests take 6 seconds.**

`golang.org/x/tools/go/packages` (`packages.Load`) is expensive. It invokes the Go type-checker on the target package, which triggers:
- Loading and type-checking all transitive imports
- Potentially invoking `go list` as a subprocess
- Caching nothing between test runs unless the build cache is warm

A single `packages.Load` call on a small package can take 2–4 seconds cold. If you have three or four tests each calling it independently, 6+ seconds is exactly what you'd expect.

**How to fix it — load once, test many:**

Use `TestMain` or a package-level `sync.Once` to load the parsed result once and share it across all tests in the package:

```go
// analyze_test.go
var (
    testPkg     *AnalysisResult
    testPkgOnce sync.Once
)

func loadTestPackage(t *testing.T) *AnalysisResult {
    t.Helper()
    testPkgOnce.Do(func() {
        appDir := filepath.Join("..", "..", "testdata", "mockapp")
        var err error
        testPkg, err = Analyze(appDir)
        if err != nil {
            panic(err) // only runs once; panic is fine here
        }
    })
    return testPkg
}

func TestAnalyzeOrders(t *testing.T) {
    result := loadTestPackage(t)
    // assert on result — no re-loading
}

func TestAnalyzeUsers(t *testing.T) {
    result := loadTestPackage(t)
    // same cached result
}
```

This turns N × 2s into 1 × 2s + N × ~0s. For a small package with 5–6 analyze tests you'd go from 10–12s to 2–3s.

**Alternative: use smaller focused fixtures for unit tests**

If you want sub-second unit tests, put tiny purpose-built fixtures in `internal/mockrex/testdata/` — single-interface Go files with no dependencies — and only use `testdata/mockapp` for integration-level golden tests:

```
internal/mockrex/testdata/
  simple_interface/
    iface.go        ← one interface, no imports beyond stdlib
  generic_interface/
    iface.go        ← tests generic type handling
  embedded_interface/
    iface.go        ← tests embedding
```

`packages.Load` on a one-file stdlib-only package is much faster than on a full app. Use these for the unit tests of individual analyzer/writer behaviors, and reserve `testdata/mockapp` for the end-to-end golden test that validates the full output.

---

### Step 7 — Update the justfile

Replace the fragile copy-and-rename setup with simpler, direct targets:

```just
# Run mockrex against the testdata app and commit the result (developer workflow)
regen-testdata: build
    cd testdata/mockapp && ../../build/mockrex

# Run integration tests (testdata module tests)
test-integration:
    cd testdata/mockapp && go test ./...

# Run all tests: root module unit tests + testdata integration tests
test: build
    go test ./...
    cd testdata/mockapp && go test ./...

# Verify generated files in testdata haven't drifted from what mockrex produces
test-golden: build
    go test ./internal/mockrex/... -run TestGolden

# CI verification: regen and assert no diff
test-ci: build
    just regen-testdata
    git diff --exit-code testdata/
    just test
```

Remove these targets entirely (they become unnecessary):
- `_setup-base`
- `test-setup`
- `test-setup-integration`
- `test-setup-clean`
- `test-isolated`
- `test-integration-clean`
- `run-example` (replace with `regen-testdata`)

---

### Step 8 — Handle `examples/` going forward

**Option A — Delete it.** `testdata/mockapp` is now the canonical test app.

**Option B — Keep as documentation only.** Strip out all test files and generated files. Leave only the source interfaces and entities as a clean human-readable example for the README. No `go.mod`, not compilable — just illustrative source snippets.

Option B is recommended if you have README links or docs pointing at `examples/`.

---

## Summary of What Changes

| Before | After |
|---|---|
| `examples/mockapp/` — source, non-compilable | `testdata/mockapp/` — self-contained, always compilable |
| `temp/mockapp-test/` — ephemeral, gitignored | Eliminated |
| `.disabled` test files | Real `.go` files |
| Generated files produced at setup time | Generated files committed to git as golden references |
| Third-party deps resolved at test-setup time | Vendored and committed alongside testdata |
| `just test-setup` required before any test | No pre-step needed |
| `go test ./...` root fails on examples | `go test ./...` root works cleanly |
| CI needs setup → test → clean dance | CI runs `go test` directly |
| analyze/writer tests each call packages.Load | Single cached load shared across tests |

---

## Definition of Done

- [ ] `testdata/mockapp/go.mod` exists with module name `mockapp`
- [ ] All source files copied, no `.disabled` files remain
- [ ] All generated files (`gen_mocks.go`, `apply_fixtures.go`, `gen_builders.go`) are committed
- [ ] `vendor/` committed if any third-party deps are present
- [ ] `cd testdata/mockapp && go test ./...` passes with no pre-steps and no network
- [ ] `go test ./...` from root passes and does **not** recurse into `testdata/mockapp`
- [ ] Integration tests use `t.TempDir()` copies and never write into `testdata/mockapp`
- [ ] Integration tests call `t.Parallel()`
- [ ] `packages.Load` is called once per test package via `sync.Once`, not per test function
- [ ] `just test` runs both cleanly
- [ ] `temp/` directory and all `test-setup*` just targets are removed
- [ ] CI pipeline passes on a clean checkout with no warm state

