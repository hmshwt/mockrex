# UniversalMocker (mockrex) — Common Brief for Junior Engineers

## Project Summary
UniversalMocker (mockrex) is a code generator and testing framework for Go projects using hexagonal (ports-and-adapters) architecture. Its goal is to make scenario-based testing effortless, especially for YAML-driven tests, with minimal boilerplate and maximum automation.

### Key Features
- **Generates typed mocks** for all port interfaces, placed in the same package for visibility.
- **Detects structs used in port methods** and generates fluent builders for them.
- **Loads fixtures from YAML** (`test/fixtures.yaml`) and builds typed Go structs automatically.
- **Loads test scenarios from YAML** and wires fixtures to mocks, so adding a test is just writing YAML.
- **Supports both universal (runtime) and typed (compile-time) mocks** — auto-detected per interface.
- **gofakeit integration** for random fixture data (optional, via build tag).
- **Drift detection** for fixtures and scenarios.

### Why This Tool?
- Avoids repetitive hand-written mocks and fixture constructors.
- Enables QA/AI to add tests without Go code.
- Ensures test data is consistent and easy to update.
- Faster onboarding for new features and engineers.

## Phased Implementation Plan
The project is built in phases. Each phase is self-contained and must pass its own tests before moving on.

### Phase 1: CLI Shell & Interface Loader
- Build a CLI that loads Go packages, finds all interfaces, and prints what it found (no code generation yet).

### Phase 2: Struct Detector & Builder Generator
- Generate a builder for each struct used in port methods. Output to `test/builders/gen_builders.go`.

### Phase 3: YAML Fixture File & Builder Runtime
- Implement `LoadFixtures` to read `fixtures.yaml` and populate the registry. Builders support registry population and lookup.

### Phase 4: Mock Code Generator
- Generate mocks for each interface (typed or universal, as needed).

### Phase 5: YAML Scenario Runner
- Build the test runner that loads scenario YAMLs, applies fixtures, runs use-cases, and asserts results.

### Phase 6: ApplyFixtures Code Generator
- Generate code to wire YAML fixture references to mock setters.

### Phase 7: Call Recording & Assertion
- Add call recording and assertion helpers to mocks and scenario runner.

### Phase 8: gofakeit Integration & Random Fixtures
- Support `fake:` directives in YAML for random data generation.

### Phase 9: Polish, Config File & CI Integration
- Add config file support, drift detection, and CI integration.

## Directory Structure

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

## Building & Development Commands

This project uses [just](https://github.com/casey/just) for build automation. Install `just` first, then run:

```bash
just                    # List all available commands
just build              # Build the mockrex CLI (output: build/mockrex)
just run-example        # Build and run dry-run on example app
just test               # Run all tests
just test-coverage      # Run tests with coverage report
just clean              # Remove build artifacts
just deps               # Install/update dependencies
just fmt                # Format code
just lint               # Run linter (requires golangci-lint)
just generate-example   # Run mockrex on example app (actual generation)
```

**Manual build (without just):**
```bash
go build -o build/mockrex ./cmd/mockrex
./build/mockrex -packages ./examples/mockapp/... -dry-run
```

## How to Work
- Read your phase plan and spec-v5.md.
- Implement your phase, ensuring all tests pass.
- When done, hand off to the next engineer.
- Ask questions if anything is unclear!

---

## Common Mistakes to Avoid

**Architecture & Design:**
1. **Import cycles** - Don't put generated code imports in shared library packages (like `testrunner`). Generate code in the same package that needs it.
2. **Over-engineering naming** - Keep it simple! Use singular categories (`user`) not plural (`users`) to avoid irregular English plurals.

**Tool Usage:**
3. **Respect build automation** - Always use `just` commands, never `cd` into directories or run manual `go test` commands.
4. **Path handling** - Use `go:embed` for templates instead of relative file paths that break when binaries run from different directories.

**Code Quality:**
5. **Clean up imports** - Remove unused imports immediately, they break compilation.
6. **Simplify nil handling** - Don't overcomplicate nil checks. Go's typed nil has specific behaviors.
7. **Test realistically** - Check error characteristics, not exact error messages that might change.

**Process:**
8. **Test incrementally** - Run tests after each significant change, not in big batches.
9. **Follow the spec** - The phased plan exists for a reason - don't skip ahead or add features prematurely.

---

Welcome to UniversalMocker. Your work here will make testing Go apps radically easier for everyone!