# spec-v3-post-discussion.md

## 1. UniversalMocker: Quick vs. Typed Modes
- **Quick mode:** Default, generates a universal, package-level mock with runtime type assertions. Enables YAML-first, zero-boilerplate onboarding. All fixtures and scenarios are authored in YAML. Compile-time safety is optional.
- **Typed mode:** Generates per-interface, compile-time safe mocks with fluent, type-safe APIs. Useful for teams wanting IDE support, static analysis, and stricter test guarantees.
- **Hybrid/auto-detect:** Generator emits universal mocks by default, but if an interface uses unexported/package types, it emits a typed mock in that package.

## 2. Why Not Always Use Universal Mock?
- **Unexported types:** If an interface uses unexported types, only code in the same package can implement it. Universal mocks outside the package cannot compile.
- **Runtime assertion fragility:** Type mismatches, fixture drift, or refactors only fail at runtime, not compile time. This can lead to late, harder-to-debug errors.
- **When universal is fine:** If all types are exported and fixtures are plain data, universal mock is fast and flexible.

## 3. Example: Compile-Time vs. Runtime Failure
- **Compile-time error:** Interface uses unexported type; universal mock outside package cannot implement it (compiler error).
- **Runtime error:** Fixture is a map, but method expects a struct pointer; type assertion fails at runtime (test panic).
- **In-package typed mock:** Can access unexported types and use package constructors, avoiding both issues.

## 4. Third-Party Interfaces
- Mocking third-party interfaces is possible if all types are exported. For best results, define your own wrapper interfaces and mock those.

## 5. AST/Types/Packages Tooling
- Only detects interface types (type X interface {...}). Structs with methods are not interfaces and are not mockable by genmock.

## 6. Package-Level Universal Mock: Pros & Cons
- **Pros:** Can access unexported types, fast onboarding, YAML-first, minimal Go code.
- **Cons:** Only runtime errors for type mismatches, less IDE support, fixture drift possible, refactor risk.

## 7. Design Philosophy
- **YAML-first:** Prioritize rapid, data-driven test authoring. Compile-time safety is optional.
- **Fixture drift check:** Add a CLI flag (e.g., --check-fixtures) to scan for YAML/Go mismatches and print a report.
- **IDE support:** Secondary; only needed for programmatic Go tests.

## 8. Comparison to mockify
- **UniversalMocker:** YAML-first, zero-boilerplate, runtime assertion, AI/QA friendly, fixture drift detection, optional compile-time mode.
- **mockify:** Go code only, compile-time safety, more verbose, less flexible for YAML/AI workflows.

## 9. Programmatic API: Fluent, Less Verbose
- **UniversalMocker (typed mode):**
  ```go
  mock := user.NewMock().WithGetUserReturn(&User{ID: "user-123"}, nil)
  // or, for singleton:
  var UserRepoMock = user.NewMock().WithGetUserReturn(...)
  ```
- **No need for t *testing.T unless you want fatal errors on missing stubs.**
- **Chainable builder methods** make the API less verbose than mockify’s .On/.Return pattern.

## 10. Summary
- UniversalMocker is unique for YAML-first, runtime-assertion, and onboarding speed.
- Compile-time mode is optional for stricter teams.
- Package-level universal mocks are pragmatic for most cases; typed mocks are needed for unexported/package types.
- Fluent, chainable APIs make programmatic use ergonomic.

---

This document summarizes the key design tradeoffs, usage patterns, and improvements discussed for UniversalMocker v3.