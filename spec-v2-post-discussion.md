spec-v2-post-discussion.md

1) Private (unexported) types and package visibility — the problem

- What can break the original plan:
  - In Go, unexported types, functions, and methods (identifiers starting with a lowercase letter) are visible only inside their declared package. If an interface method signature refers to an unexported type (as a parameter, return value, or named type), a mock implemented in a different package cannot reference that unexported type. The generated mock will fail to compile or will not satisfy the interface.
  - Another failure mode: Some interfaces are declared in package A but use helper types declared unexported in package A. Implementing that interface from package B is impossible because package B cannot name those helper types or construct values of those types.
  - Unexported methods are irrelevant for interfaces (methods are just signatures), but any dependency on package-scoped types prevents cross-package implementation.

- Concrete example:
  - package user:
    type userID struct { id string } // unexported
    type UserRepo interface {
      GetByID(ctx context.Context, id userID) (*User, error)
    }
  - A mock generated in package test/mocks cannot reference userID and so cannot define GetByID with the same signature.

- How package-level generation fixes it:
  - Generate the mock files in the same package where the interface is declared (or in the same package using the same package name). This gives the generated code full access to unexported types and functions. It can therefore implement the interface exactly, preserving compile-time compatibility.
  - Practically: the generator should emit files with the same package clause (or use package <pkg> and place files adjacent to the original code) or use `package <pkg> // nolint:golint` style to avoid visible collisions. (Prefer placing them next to the interfaces in a `mocks` subdirectory whose go package is the same as the source package.)

2) Why per-package mocks are necessary, not just "universal" mocks

- A universal map-backed mock depends on storing and restoring values of arbitrary types via interface{}; when types are unexported, even storing them is possible, but type assertions and constructing return values from other packages is error-prone and often impossible. Generating code inside the package avoids all these issues.
- Per-package typed mocks give stronger guarantees, better IDE support, and simpler compile-time errors.

3) Explanation: per-method function fields + helper setters (lines 43-44)

- Pattern explained:
  - For each method on an interface, generate a corresponding function-typed field on the mock struct, e.g.:

    type UserRepoMock struct {
      GetUserFn func(ctx context.Context, id string) (entity.User, error)
    }

  - The mock's implementation of the interface method simply delegates to that function field (if set) or panics with a descriptive message if unset.

  - This pattern is flexible: tests can assign closures capturing test-scoped variables (calls, recorded args) or simple functions that return fixtures.

- Helper setters:
  - Convenience methods like SetGetUser(func(...) (...)) or SetGetUserReturn(user entity.User, err error) reduce boilerplate in tests and make ApplyFixtures easier to generate. Two flavors:
    - Setter that accepts a function (for dynamic behavior).
    - Setter that accepts fixed return values (for simple cases): SetGetUserReturn(user, nil)

  - These are generated to be strongly typed and help with fixture application: ApplyFixtures can call SetGetUserReturn with the fixture instance.

4) CLI generator configuration and parameters

- CLI flags recommended:
  - -packages (glob or comma-separated list): which packages to scan for interfaces. Example: `./internal/...` or `github.com/my/repo/internal/*/ports`.
  - -out (path template): where to write output, e.g., `{{.PkgDir}}/mocks/gen_mocks.go` or a single output dir.
  - -mode: `per-package` | `universal` | `both`.
  - -include / -exclude globs: filter interfaces by name or file path.
  - -force (overwrite generated files) / -dry-run.
  - -insert-go-generate (bool): add //go:generate comment to source files.
  - -helpers (flags): toggle generation of setters, cloning helpers, or universal fallbacks.
  - -package-rename: option to emit as `package foo_test` vs `package foo`.

- Defaults (recommended): per-package generation, output written adjacent to the source package in `mocks/gen_mocks.go`, and a `--out` template to override.

5) Coherency of mocks and fixtures (project layout and configurability)

- Recommended defaults (configurable via CLI):
  - Fixtures: `test/fixtures` (or `internal/testfixtures`) — constructors and maps for named fixtures.
  - Scenarios: `test/scenarios/*.yaml` or `testdata/scenarios`.
  - Generated mocks: in-package `mocks/gen_mocks.go` (i.e., src package dir with file matching package name), or `pkg/.../mocks/gen_mocks.go`.
  - Generated helpers (ApplyFixtures) live with mocks.

- Provide a config file (yaml) `genmock.yaml` optional, allowing teams to set per-project defaults so developers don't pass flags each time.

6) Fixture Registry design and required functions per struct

- Minimal API per entity type T:
  - func NewT() *T                  // default instance
  - func CloneT(in *T) *T           // deep copy helper
  - map[string]func() *T           // registry to map names to constructor functions

- Optional developer-friendly additions:
  - Named constructors: NewT<Variant>() (e.g., NewUserAdmin)
  - With... builder methods for chained customization: func NewUser(opts ...UserOption) *User
  - Random factory: func RandomUser(r *rand.Rand) *User or func FakeUser() *User that uses gofakeit

- How many functions: At minimum 2 per struct (New + Clone) + 1 registry entry per named fixture. For better DX, add 1-3 named variants per commonly used fixture.

7) expect_output vs expect_output_fields vs expect_error (schema and semantics)

- UX proposal:
  - By default, expect_output implies full equality assertion (deep-equal).
  - Add `expect_output_fields` (map of JSON paths or dotted field paths) for partial matching.
  - `expect_error` asserts error presence and optionally type/message details.

- Mutual exclusivity:
  - Enforce that `expect_output` and `expect_output_fields` should not both be present (makes semantics unambiguous).
  - `expect_error` may coexist with `expect_output_fields` only if semantics are clear (e.g., expect error and partial output). But simpler rule: Make them mutually exclusive — one scenario asserts either output or error.

- Example YAML snippet:
  - name: "Happy path"
    input: {...}
    expect_output: {...}           # full equality
  - name: "Partial match"
    input: {...}
    expect_output_fields:
      user.id: "123"
      user.roles[0]: "admin"
  - name: "Error"
    input: {...}
    expect_error:
      type: "*errors.NotFound"
      message_contains: "missing"

8) Leveraging gofakeit

- Where to use it:
  - Provide optional factory functions that use gofakeit to produce realistic fixture values (RandomUser, FakeInvoice).
  - Integrate into the fixture registry so a name like `random.user` can produce a fakely-populated User struct.
  - Use gofakeit in property-based/fuzz scenarios to generate many scenario variants automatically.

- Caveats:
  - Adds a dependency; make it optional and gated behind a build tag or module dependency only in test builds.
  - Ensure determinism: wire a seeded generator (use `gofakeit.Seed(42)` or accept a seed in factories) for reproducible tests.

9) Project directory structure (suggested)

/ (repo root)
  cmd/genmock/           # generator CLI
  internal/domain/ports/  # interface packages
  pkg/                   # library code
  test/fixtures/         # named fixture constructors and registries
  test/scenarios/        # YAML scenario files
  examples/mockapp/      # example project using generator (mockApp)
  scripts/ci-gen.sh      # convenience script for CI generation

- Example for generated files: in `internal/domain/ports/user/mocks/gen_mocks.go` with package `user`.
- Example for ApplyFixtures helpers: `internal/domain/ports/user/mocks/apply_fixtures.go` (generated).

10) mockApp — a local sample app for testing the generator

- Create `examples/mockapp` as a minimal Go module that contains a few interfaces in `internal/ports` and a small usecase. CI runs genmock for that example and runs tests to ensure generator correctness.
- This is essential for verifying cross-package visibility and generator options.

11) Critique: usefulness, target audience, caveats

- Usefulness:
  - Reduces repetitive mock boilerplate across medium-to-large Go codebases with many ports/adapters.
  - Encourages scenario-driven tests written as data (YAML), useful for product/QA collaboration and AI-driven test generation.

- Target audience:
  - Backend services with hexagonal architecture (ports/adapters).
  - Teams with non-trivial domain entities and many integration-like unit tests.
  - Platform teams building internal testing tooling.

- Tradeoffs & things to keep in mind:
  - Generator complexity and maintenance burden — add tests for generator itself and sample app.
  - Generated code churn must be handled (decide commit vs generate on CI policy).
  - Developer ergonomics: ensure fast generation and clear, small diffs.
  - Dependency management: avoid heavy runtime deps for produced tests.
  - Security: prohibit/scan secrets in fixtures; provide an opt-in secret-scan hook.

12) Follow-up questions (to continue grilling loop)

1. Should generated mocks be committed to VCS or always generated in CI/go:generate? (Affects reviewability vs CI latency)
2. Preferred default locations for fixtures and generated mocks? Accept the suggested defaults or propose alternatives?
3. Should gofakeit be an optional test-only dependency (Recommended) or a required dependency of the project?
4. Do you want an optional universal, map-backed mock emitted for quick ad-hoc tests, or only strongly typed mocks?
5. Naming convention for fixtures: `registryName.fixtureName` with dot notation OK?

Please answer question 1 to continue; more targeted questions will follow after that.

---

Additional clarifications requested by reviewer:

A) "Optional universal, map-backed mock" — what it means and how it differs from current implementation

- Meaning: a universal map-backed mock stores return values in a map keyed by method identifier (e.g., "pkg.Interface.Method"). Each entry is an opaque container (interface{} or Result) that the mock looks up at runtime and type-asserts to produce return values. It is lightweight to generate and flexible for ad-hoc scenarios.
- Difference to per-package typed mocks: the universal mock is runtime-typed (interface{} + assertions) and lives outside the source package; typed mocks are generated inside the package and have method signatures that match exactly, giving compile-time safety and IDE completion. The universal mock is a quick fallback for small, exploratory tests; typed mocks are the recommended default for scenario tests.

B) Primary purpose vs expanded capability

- Primary goal preserved: make YAML-based scenario tests viable and easy to author.
- Expanded capability: typed mocks and helpers are intentionally usable programmatically in traditional Go tests. This is by-design: generating typed setters and helper functions makes both YAML-driven and code-driven tests ergonomic. So yes — fixtures and generated mocks can be used from test code as well, but the generator's focus remains scenario-first.

C) Significance of `internal/domain/ports/` in the directory structure

- This path is a convention: it groups packages that declare domain "ports" (interfaces representing dependencies/adapters). The generator scans these packages to discover interfaces to mock. It is not special to Go — any directory containing interfaces can be targeted — but keeping interfaces under `internal/domain/ports` signals intent and helps globbing (e.g., `./internal/domain/ports/...`).

D) Removing `pkg/` and keeping everything in `internal` — concrete generator layout

Recommended layout when keeping everything under `internal` (no `pkg`):

/ (repo root)
  cmd/genmock/                      # CLI entrypoint (main.go)
  internal/genmock/                 # generator library (loader, templates, writer, config)
    loader.go       # uses golang.org/x/tools/go/packages to load target packages
    analyze.go      # inspects AST/types to find interfaces and signatures
    templates/      # text/template or go:embed templates for generated code
      mock.tmpl
      apply_fixtures.tmpl
    writer.go       # emits files, handles formatting and goimports
    config.go       # parsing genmock.yaml defaults
  internal/domain/ports/...         # interface packages (target of generation)
  test/fixtures/                    # fixture constructors and registries
  test/scenarios/                   # YAML files
  examples/mockapp/                 # example app for end-to-end testing

- Output strategy: by default, write generated files adjacent to the source package in `<pkgdir>/mocks/gen_mocks.go` and `<pkgdir>/mocks/apply_fixtures.go`. The CLI `-out` template overrides this.
- Templates: keep them in internal/genmock/templates and embed them into the CLI via //go:embed so cmd/genmock is a thin wrapper.
- Package reader: internal/genmock/loader.go uses packages.Load with configured build flags and module-aware loading.

E) More about fixtures and how many functions per struct

- Minimal for each domain entity type T:
  - NewT() *T            // default instance
  - CloneT(*T) *T        // deep copy
  - Registry map: map[string]func() *T // mapping names to constructors
- Convenience: for common variants add NewTVariant() functions (e.g., NewUserAdmin), and optionally WithOption builders.
- ApplyFixtures generated helpers will call the appropriate constructor and then a typed setter (e.g., mock.SetGetUserReturn(CloneUser(NewUserAdmin()), nil)). Clone ensures tests get fresh instances.

F) expect_output behavior and mutual exclusivity

- Implement as suggested: `expect_output` defaults to full deep-equal; `expect_output_fields` for partial matching; enforce that `expect_output` and `expect_output_fields` are mutually exclusive. `expect_error` is exclusive with output assertions in simplest mode; allow a mode flag to permit combined assertions later if needed.

G) Using gofakeit

- Make gofakeit an optional test-only dependency. Implement `test/fixtures/fake_*` factories that are enabled with a build tag (e.g., `// +build faketest`) or added to test deps only.
- Factories take an optional seed for determinism. Expose both seeded and randomized helpers.

H) Next grilling questions (pick one):
  1) Confirm: generated files should be committed to VCS (you chose this earlier) — confirm CI should also regenerate and verify they are unchanged? (Recommended to run CI check but keep files committed.)
  2) Fixture location: stick with `test/fixtures` or move to `internal/testfixtures`? (Which do you prefer?)
  3) Should generator support an `--universal` quick-mode to emit a map-backed mock for fast exploratory tests, or skip it entirely?

Reply by choosing one option (use the ask_user tool) so the loop continues.

