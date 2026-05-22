# Phase 6 Plan: ApplyFixtures Code Generator

## What Has Been Built So Far
- Complete generator pipeline (Phases 1-4)
- Builder generation and fixture loading (Phases 2-3)
- Mock generation for all interfaces (Phase 4)
- YAML scenario runner with assertions (Phase 5)

## Where to Find Previous Code
- `/internal/mockrex/` — complete generator with templates
- `/test/builders/gen_builders.go` — builders with `ResolveXxx` functions
- `/internal/domain/ports/**/mocks/gen_mocks.go` — generated mocks with setters
- `/internal/testrunner/` — scenario runner and assertion logic
- `/examples/mockapp/test/fixtures.yaml` — example fixtures
- `/examples/mockapp/test/scenarios/` — example scenarios

## What You Need to Implement
- `internal/mockrex/templates/apply_fixtures.tmpl` — template for ApplyFixtures generation
- Update `internal/mockrex/analyze.go` — map method return types to builder resolvers
- Update `internal/mockrex/writer.go` — emit `apply_fixtures.go` for each interface package

## What `apply_fixtures.go` Contains

For each interface `FooBar` with methods that return domain entities, generate:

```go
package <package-name>

import (
    "fmt"
    "testing"
    "github.com/yourorg/app/test/builders"
)

// ApplyFixtures wires fixture references from a YAML scenario onto a FooBarMock.
// fixtureMap keys are "Interface.Method" strings. Values are "category.fixtureName" strings.
// Fixtures are resolved from the in-memory registry populated at test startup from fixtures.yaml.
func ApplyFixtures(t *testing.T, mock *FooBarMock, fixtureMap map[string]string) error {
    for key, ref := range fixtureMap {
        switch key {
        case "FooBar.GetMethod":
            if ref == "" {
                // empty ref treated as "not configured" — skip
                continue
            }
            result, err := builders.ResolveXxx(ref)
            if err != nil {
                return fmt.Errorf("ApplyFixtures: %w", err)
            }
            if result == nil {
                // nil sentinel — fixture was defined as nil in fixtures.yaml
                mock.SetGetMethodReturn(nil, fmt.Errorf("not found"))
                continue
            }
            mock.SetGetMethodReturn(result, nil)
        case "FooBar.SaveMethod":
            // methods with error-only return or void return
            mock.SetSaveMethodReturn(nil)
        default:
            return fmt.Errorf("ApplyFixtures: unknown fixture key %q — check your YAML", key)
        }
    }
    return nil
}
```

## Mapping Return Types to Resolvers

The generator needs to know which builder resolver to call for each method return type. This mapping comes from `fixture_builder_map` in `mockrex.yaml`:

```yaml
fixture_builder_map:
  users:    "*entity.User"
  payments: "*entity.Payment"
```

The generator:
1. Reads the return type of each method (e.g. `*entity.User`)
2. Looks it up in `fixture_builder_map` to find the category name (e.g. `users`)
3. Emits a call to the corresponding `builders.ResolveUser()`

## Nil Sentinel Handling

Special fixture names like `users.notFound` are registered as `nil` in the fixture registry (via empty `{}` in YAML). `ApplyFixtures` detects these and sets the mock to return an appropriate error:

```go
if result == nil {
    mock.SetGetMethodReturn(nil, fmt.Errorf("not found"))
    continue
}
```

The error message should be descriptive: "not found" for Get methods, "validation failed" for Save methods, etc. Use a sensible default based on method name.

## Template Variables Available
- `PackageName` — package name
- `InterfaceName` — interface name
- `Methods` — slice of method info with:
  - `Name` — method name
  - `QualifiedName` — "InterfaceName.Method"
  - `ReturnTypes` — slice of return type expressions
  - `BuilderCategory` — category name for first entity return (if any)
  - `HasErrorReturn` — true if last return is `error`
  - `IsVoid` — true if no returns or only error return

## Cases to Handle in Switch Statement

### Case 1: Method returns entity and error
```go
case "UserRepo.GetUser":
    result, err := builders.ResolveUser(ref)
    if err != nil {
        return fmt.Errorf("ApplyFixtures: %w", err)
    }
    if result == nil {
        mock.SetGetUserReturn(nil, fmt.Errorf("user not found"))
        continue
    }
    mock.SetGetUserReturn(result, nil)
```

### Case 2: Method returns only error (void action)
```go
case "UserRepo.SaveUser":
    mock.SetSaveUserReturn(nil)
```

### Case 3: Method not in fixture map (no fixture configured)
```go
// Empty ref or missing key → skip, mock not configured for this method
if ref == "" {
    continue
}
```

### Case 4: Unknown method (YAML error)
```go
default:
    return fmt.Errorf("ApplyFixtures: unknown fixture key %q — check your YAML", key)
```

## Implementation Steps

### 1. Update `analyze.go`
Add function to map return types to fixture categories:
```go
func (a *Analyzer) ResolveFixtureCategory(returnType string) (string, bool) {
    for category, typeExpr := range a.Config.FixtureBuilderMap {
        if typeExpr == returnType {
            return category, true
        }
    }
    return "", false
}
```

### 2. Update `MethodInfo` struct
Add fields needed by template:
```go
type MethodInfo struct {
    Name             string
    QualifiedName    string  // "Interface.Method"
    ReturnTypes      []string
    BuilderCategory  string  // populated if first return is a known fixture type
    HasErrorReturn   bool
    IsVoid           bool
}
```

### 3. Create `apply_fixtures.tmpl`
Template must:
- Iterate over all methods on the interface
- Generate switch case per method
- Handle nil sentinel fixtures
- Generate appropriate error returns based on method name

### 4. Update `writer.go`
Add function to emit `apply_fixtures.go`:
```go
func (w *Writer) WriteApplyFixtures(info InterfaceInfo, buildersOutput string) error
```

## What to Test
- `TestApplyFixtures_WiresCorrectMock` — correct mock method is configured
- `TestApplyFixtures_NilSentinel_SetsErrorReturn` — nil fixtures return errors
- `TestApplyFixtures_EmptyRef_SkipsMethod` — empty refs don't configure mocks
- `TestApplyFixtures_UnknownKey_ReturnsDescriptiveError` — bad YAML keys fail clearly
- `TestApplyFixtures_UnknownFixtureRef_ReturnsDescriptiveError` — bad fixture refs fail clearly
- `TestEndToEnd_YAMLToTestResult` — full flow: fixtures.yaml → scenario → mock → execution
- `TestApplyFixtures_VoidReturn_Methods` — methods with no entity return work
- `TestApplyFixtures_MultipleEntityReturns` — methods returning multiple entities handled (TODO comment)

## Example End-to-End Test
```go
func TestEndToEnd_YAMLToTestResult(t *testing.T) {
    // 1. Load fixtures
    if err := testrunner.LoadFixtures("../../test/fixtures.yaml"); err != nil {
        t.Fatal(err)
    }
    
    // 2. Load scenario
    scenarios, err := testrunner.LoadScenarios("../../test/scenarios/get_user_test.yaml")
    if err != nil {
        t.Fatal(err)
    }
    
    // 3. Run scenario
    sc := scenarios[0] // "Happy path"
    mock := portmocks.NewUserRepoMock(t)
    if err := portmocks.ApplyFixtures(t, mock, sc.Fixtures); err != nil {
        t.Fatal(err)
    }
    
    // 4. Execute use-case
    svc := user.NewGetUserUseCase(mock)
    var input user.GetUserInput
    sc.UnmarshalInput(t, &input)
    output, err := svc.Execute(context.Background(), input)
    
    // 5. Assert
    sc.Assert(t, output, err)
}
```

## Success Criteria
- `apply_fixtures.go` generated for each interface package
- Fixture references resolve to correct builder calls
- Nil sentinel fixtures trigger error returns
- Unknown fixture keys return descriptive errors
- Full end-to-end flow works: YAML scenario → mock → execution → assertion
- All test scenarios pass

---

When done, hand off to Phase 7 engineer.
